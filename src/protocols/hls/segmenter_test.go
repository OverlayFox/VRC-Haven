package hls_test

import (
	"bytes"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/yapingcat/gomedia/go-codec"

	"github.com/OverlayFox/VRC-Haven/src/buffer"
	"github.com/OverlayFox/VRC-Haven/src/protocols/hls"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

// checkSegmentStart fails unless the segment starts with PAT, PMT and a keyframe, which players need to start decoding.
func checkSegmentStart(t *testing.T, data []byte) {
	t.Helper()

	const packetSize = 188
	if len(data) < 3*packetSize {
		t.Fatalf("segment has only %d bytes", len(data))
	}
	for i, want := range []uint16{0, 0x1000, 0x100} { // PAT, PMT, video
		pkt := data[i*packetSize:]
		if pid := uint16(pkt[1]&0x1F)<<8 | uint16(pkt[2]); pkt[0] != 0x47 || pid != want {
			t.Errorf("packet %d has PID 0x%X, want 0x%X", i, pid, want)
		}
	}
	if !bytes.Contains(data[2*packetSize:3*packetSize], []byte{0, 0, 0, 1, 0x65}) {
		t.Error("the first video packet has no keyframe")
	}
}

func checkDiscontinuities(t *testing.T, playlist *hls.LivePlaylist, want int) {
	t.Helper()

	segments := playlist.DiscontinuitySegments()
	if len(segments) != want {
		t.Errorf("%d segments follow a discontinuity, want %d", len(segments), want)
	}
	for _, data := range segments {
		checkSegmentStart(t, data)
	}
	rendered := playlist.Rendered()
	if got := strings.Count(rendered, "#EXT-X-DISCONTINUITY\n") + strings.Count(rendered, "#EXT-X-DISCONTINUITY-SEQUENCE:1\n"); got != want {
		t.Errorf("playlist has %d discontinuities, want %d:\n%s", got, want, rendered)
	}
}

func TestOverdueSegmentIsDropped(t *testing.T) {
	const (
		frameRate = 10
		seconds   = 25 // short enough that the segment after a drop is still in memory at the end
	)
	everySecond := func(i int) bool { return i%frameRate == 0 }
	from10sTo22s := func(i int) bool { return i > 10*frameRate && i < 22*frameRate }

	tests := map[string]struct {
		isKeyframe func(frame int) bool
		noVideo    func(frame int) bool
		clockBack  bool // the clock goes back by an hour after 10s
		wantDrops  int
	}{
		"keyframes every second": {isKeyframe: everySecond},
		"keyframes every 4s":     {isKeyframe: func(i int) bool { return i%(4*frameRate) == 0 }},
		"keyframes stop":         {isKeyframe: func(i int) bool { return everySecond(i) && !from10sTo22s(i) }, wantDrops: 1},
		"only audio":             {isKeyframe: everySecond, noVideo: from10sTo22s, wantDrops: 1},
		"clock goes back":        {isKeyframe: everySecond, clockBack: true, wantDrops: 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var logs bytes.Buffer
				stream := hls.NewLiveStream()
				conn := hls.NewConnection(t.Context(), zerolog.New(&logs), stream)
				defer conn.Close()
				if err := conn.StartSegmenter(); err != nil {
					t.Fatal(err)
				}

				write := func(cid codec.CodecID, ts time.Duration, data []byte) {
					frame, err := buffer.NewFrameFromData(types.FrameHeader{Cid: cid, Pts: ts, Dts: ts}, data)
					if err != nil {
						t.Fatal(err)
					}
					conn.WriteFrame(frame)
				}

				maxOpenBytes := 0
				for i := range frameRate * seconds {
					ts := 2*time.Hour + time.Duration(i)*time.Second/frameRate
					if tt.clockBack && i > 10*frameRate {
						ts -= time.Hour
					}
					if tt.noVideo == nil || !tt.noVideo(i) {
						nalu := []byte{0, 0, 0, 1, 0x41, 0x9A}
						if tt.isKeyframe(i) {
							nalu = []byte{0, 0, 0, 1, 0x65, 0x88}
						}
						write(codec.CODECID_VIDEO_H264, ts, nalu)
					}
					write(codec.CODECID_AUDIO_AAC, ts, []byte{0xFF, 0xF1, 0x4C, 0x80, 0x01, 0x1F, 0xFC, 0x00})
					maxOpenBytes = max(maxOpenBytes, conn.OpenSegmentBytes())
					time.Sleep(time.Second / frameRate)
				}

				if got := strings.Count(logs.String(), "No keyframe ended the HLS segment in time"); got != tt.wantDrops {
					t.Errorf("dropped %d segments, want %d", got, tt.wantDrops)
				}
				// Each of these tiny frames takes one TS packet, and every keyframe adds the PAT and PMT
				limit := int(hls.MaxSegmentOpenTime/time.Second) * frameRate * 4 * 188
				if maxOpenBytes == 0 || maxOpenBytes > limit {
					t.Errorf("the open segment grew to %d bytes, want at most %d", maxOpenBytes, limit)
				}
				checkDiscontinuities(t, stream.Playlist(), tt.wantDrops)
			})
		})
	}
}
