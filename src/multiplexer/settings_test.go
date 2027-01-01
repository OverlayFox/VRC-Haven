package multiplexer_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asticode/go-astits"
	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/multiplexer"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

func startEnforcingDemuxer(t *testing.T, enforce bool) (chan packet.Packet, <-chan types.Frame, <-chan error) {
	t.Helper()
	demuxer := multiplexer.NewMpegTsDemuxer(t.Context(), zerolog.Nop(), multiplexer.Settings{
		InputBufferCap:         50,
		OutputBufferCap:        1000,
		AudioDriftLimit:        20 * time.Millisecond,
		EnforceEncoderSettings: enforce,
	})
	t.Cleanup(demuxer.Close)
	pktChan := make(chan packet.Packet, 1000)
	frames, errs := demuxer.StartDemuxer(pktChan)
	return pktChan, frames, errs
}

func newTSWriterWithTracks(t *testing.T, video, audio astits.StreamType) *tsWriter {
	t.Helper()
	w := &tsWriter{t: t}
	w.muxer = astits.NewMuxer(context.Background(), &w.buf)
	for pid, streamType := range map[uint16]astits.StreamType{videoPID: video, audioPID: audio} {
		if err := w.muxer.AddElementaryStream(astits.PMTElementaryStream{ElementaryPID: pid, StreamType: streamType}); err != nil {
			t.Fatal(err)
		}
	}
	w.muxer.SetPCRPID(videoPID)
	return w
}

func receivedError(errs <-chan error) error {
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}

func TestDemuxerRejectsUnsupportedCodecs(t *testing.T) {
	const h264, aac = astits.StreamTypeH264Video, astits.StreamTypeAACAudio
	tests := map[string]struct {
		video, audio astits.StreamType
		relaxed      bool
		want         error
	}{
		"H.264 and AAC":      {video: h264, audio: aac},
		"H.265":              {video: astits.StreamTypeH265Video, audio: aac, want: multiplexer.ErrUnsupportedCodec},
		"AV1":                {video: astits.StreamTypePrivateData, audio: aac, want: multiplexer.ErrUnsupportedCodec},
		"Opus":               {video: h264, audio: astits.StreamTypePrivateData, want: multiplexer.ErrUnsupportedCodec},
		"MP3":                {video: h264, audio: astits.StreamTypeMPEG1Audio, want: multiplexer.ErrUnsupportedCodec},
		"H.265 on an escort": {video: astits.StreamTypeH265Video, audio: aac, relaxed: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pktChan, frames, errs := startEnforcingDemuxer(t, !tt.relaxed)
				w := newTSWriterWithTracks(t, tt.video, tt.audio)
				sendTS(pktChan, w.tables())
				sendTS(pktChan, w.tables()) // a table is only complete once the next packet of its PID starts
				synctest.Wait()

				if err := receivedError(errs); !errors.Is(err, tt.want) {
					t.Fatalf("got error %v, want %v", err, tt.want)
				}
				if tt.want != nil {
					if _, ok := <-frames; ok {
						t.Fatal("the demuxer did not stop")
					}
				}
			})
		})
	}
}

func TestDemuxerEnforcesKeyframeInterval(t *testing.T) {
	const (
		frameRate = 10
		seconds   = 20
	)
	every := func(frames int) func(int) bool {
		return func(i int) bool { return i%frames == 0 }
	}
	tests := map[string]struct {
		isKeyframe func(frame int) bool
		skipAt     int // the clock jumps by an hour at this frame
		relaxed    bool
		wantAfter  time.Duration // zero if the demuxer must not give up
	}{
		"1s":                      {isKeyframe: every(10)},
		"1.2s":                    {isKeyframe: every(12)},
		"scene cuts in between":   {isKeyframe: func(i int) bool { return i%10 == 0 || i%7 == 0 }},
		"2s":                      {isKeyframe: every(20), wantAfter: 5500 * time.Millisecond},
		"4s":                      {isKeyframe: every(40), wantAfter: 5500 * time.Millisecond},
		"no keyframes":            {isKeyframe: func(int) bool { return false }, wantAfter: 5 * time.Second},
		"one lost keyframe":       {isKeyframe: func(i int) bool { return i%10 == 0 && i != 100 }},
		"wrong for the first 4s":  {isKeyframe: func(i int) bool { return i%20 == 0 || (i > 40 && i%10 == 0) }},
		"changes to 2s after 10s": {isKeyframe: func(i int) bool { return i%20 == 0 || (i <= 100 && i%10 == 0) }, wantAfter: 15500 * time.Millisecond},
		"clock jumps":             {isKeyframe: every(10), skipAt: 55},
		"2s on an escort":         {isKeyframe: every(20), relaxed: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				pktChan, _, errs := startEnforcingDemuxer(t, !tt.relaxed)
				w := newTSWriterWithTracks(t, astits.StreamTypeH264Video, astits.StreamTypeAACAudio)
				sendTS(pktChan, w.tables())

				for i := range frameRate * seconds {
					pts := int64(i) * 90_000 / frameRate
					if tt.skipAt > 0 && i >= tt.skipAt {
						pts += 3600 * 90_000
					}
					nalu := []byte{0, 0, 0, 1, 0x41, 0x9A}
					if tt.isKeyframe(i) {
						nalu = []byte{0, 0, 0, 1, 0x65, 0x88}
					}
					sendTS(pktChan, bytes.Join([][]byte{w.pes(videoPID, 0xE0, pts, nalu), w.audio(pts)}, nil))
					synctest.Wait()

					if err := receivedError(errs); err != nil {
						// A frame is only complete once the next one starts
						after := time.Duration(i-1) * time.Second / frameRate
						if !errors.Is(err, multiplexer.ErrKeyframeInterval) || after != tt.wantAfter {
							t.Fatalf("gave up after %s with %v, want %s", after, err, tt.wantAfter)
						}
						return
					}
					time.Sleep(time.Second / frameRate)
				}
				if tt.wantAfter != 0 {
					t.Fatal("the demuxer never gave up")
				}
			})
		})
	}
}
