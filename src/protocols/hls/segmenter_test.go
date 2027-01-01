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

func TestOverdueSegmentIsDropped(t *testing.T) {
	const (
		frameRate = 10
		seconds   = 30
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
				playlist := stream.Playlist().Rendered()
				if got := strings.Count(playlist, "#EXT-X-DISCONTINUITY\n") + strings.Count(playlist, "#EXT-X-DISCONTINUITY-SEQUENCE:1\n"); got != tt.wantDrops {
					t.Errorf("playlist has %d discontinuities, want %d:\n%s", got, tt.wantDrops, playlist)
				}
			})
		})
	}
}
