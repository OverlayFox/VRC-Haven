package hls_test

import (
	"bytes"
	"context"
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

func trackFrames(t *testing.T, cid codec.CodecID, start, interval time.Duration, n int) []types.Frame {
	t.Helper()

	frames := make([]types.Frame, n)
	for i := range frames {
		ts := start + time.Duration(i)*interval
		frame, err := buffer.NewFrameFromData(types.FrameHeader{Cid: cid, Pts: ts, Dts: ts}, []byte{1})
		if err != nil {
			t.Fatal(err)
		}
		frames[i] = frame
	}
	return frames
}

func TestInterleaveOrdersBacklogByTimestamp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		videoCh := make(chan types.Frame, 250)
		audioCh := make(chan types.Frame, 250)
		var got []time.Duration
		go hls.Interleave(t.Context(), videoCh, audioCh, func(f types.Frame) {
			got = append(got, f.Header().Dts)
		})

		// The whole video backlog is there before the first audio frame
		for _, f := range trackFrames(t, codec.CODECID_VIDEO_H264, 0, 20*time.Millisecond, 100) {
			videoCh <- f
		}
		time.Sleep(hls.TrackStallTimeout / 2)
		synctest.Wait()
		if len(got) != 0 {
			t.Fatalf("wrote %d video frames without waiting for audio", len(got))
		}
		for _, f := range trackFrames(t, codec.CODECID_AUDIO_AAC, 0, 21*time.Millisecond, 100) {
			audioCh <- f
		}
		synctest.Wait()

		if len(got) < 190 {
			t.Fatalf("wrote %d frames, want at least 190", len(got))
		}
		for i := 1; i < len(got); i++ {
			if got[i] < got[i-1] {
				t.Fatalf("frame %d has timestamp %s after %s", i, got[i], got[i-1])
			}
		}
	})
}

func TestInterleaveOrdersAgainAfterAStall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		videoCh := make(chan types.Frame, 250)
		audioCh := make(chan types.Frame, 250)
		written := 0
		go hls.Interleave(t.Context(), videoCh, audioCh, func(types.Frame) { written++ })

		// Both tracks are silent, then only video arrives
		time.Sleep(2 * hls.TrackStallTimeout)
		videoCh <- trackFrames(t, codec.CODECID_VIDEO_H264, 0, 0, 1)[0]
		time.Sleep(2 * hls.TrackStallTimeout)
		synctest.Wait()
		if written != 1 {
			t.Fatalf("wrote %d frames while audio stalled, want 1", written)
		}

		// Audio is back, so video has to wait for it again
		audioCh <- trackFrames(t, codec.CODECID_AUDIO_AAC, 0, 0, 1)[0]
		synctest.Wait()
		for _, f := range trackFrames(t, codec.CODECID_VIDEO_H264, 20*time.Millisecond, 20*time.Millisecond, 100) {
			videoCh <- f
		}
		synctest.Wait()
		if written > 3 {
			t.Errorf("wrote %d frames, video did not wait for audio", written)
		}
	})
}

func TestInterleaveDoesNotHoldBackATrack(t *testing.T) {
	const videoFrames = 100

	tests := map[string]struct {
		audioFrames int
		audioStart  time.Duration
	}{
		"no audio":                    {0, 0},
		"audio timestamps far ahead":  {50, time.Hour},
		"audio timestamps far behind": {200, -time.Hour},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				videoCh := make(chan types.Frame, 250)
				audioCh := make(chan types.Frame, 250)
				written := 0
				go hls.Interleave(t.Context(), videoCh, audioCh, func(types.Frame) { written++ })

				for _, f := range trackFrames(t, codec.CODECID_VIDEO_H264, 0, 20*time.Millisecond, videoFrames) {
					videoCh <- f
				}
				for _, f := range trackFrames(t, codec.CODECID_AUDIO_AAC, tt.audioStart, 21*time.Millisecond, tt.audioFrames) {
					audioCh <- f
				}
				if tt.audioFrames > 0 {
					// Only the last frame may still wait for the other track
					synctest.Wait()
					if written < videoFrames+tt.audioFrames-1 {
						t.Errorf("wrote %d frames before the stall timeout, one track held back the other", written)
					}
				}
				time.Sleep(2 * hls.TrackStallTimeout)
				synctest.Wait()

				if want := videoFrames + tt.audioFrames; written != want {
					t.Errorf("wrote %d frames, want %d", written, want)
				}
			})
		})
	}
}

func TestInterleaveStops(t *testing.T) {
	stop := map[string]func(cancel context.CancelFunc, videoCh, audioCh chan types.Frame){
		"context done": func(cancel context.CancelFunc, _, _ chan types.Frame) { cancel() },
		"video ends":   func(_ context.CancelFunc, videoCh, _ chan types.Frame) { close(videoCh) },
		"audio ends":   func(_ context.CancelFunc, _, audioCh chan types.Frame) { close(audioCh) },
	}

	for name, end := range stop {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				videoCh := make(chan types.Frame)
				audioCh := make(chan types.Frame)
				done := make(chan struct{})
				go func() {
					hls.Interleave(ctx, videoCh, audioCh, func(types.Frame) {})
					close(done)
				}()

				end(cancel, videoCh, audioCh)
				<-done
			})
		})
	}
}

func TestMonitorStallWarningAfterReconnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stream := hls.NewLiveStream()
		stream.BeginFeed()
		stream.AddSegment(time.Second)
		stream.EndFeed()

		var logs bytes.Buffer
		conn := hls.NewConnection(t.Context(), zerolog.New(&logs), stream)
		defer conn.Close()
		conn.StartMonitor()

		stallWarnings := func() int {
			time.Sleep(30 * time.Second)
			synctest.Wait()
			return strings.Count(logs.String(), "HLS playlist stopped advancing")
		}

		if n := stallWarnings(); n != 0 {
			t.Errorf("logged %d stall warnings before the first segment, want 0", n)
		}
		logs.Reset()
		conn.FinishSegment(time.Second)
		if n := stallWarnings(); n != 1 {
			t.Errorf("logged %d stall warnings after segments stopped, want 1", n)
		}
	})
}
