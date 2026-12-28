package multiplexer_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/multiplexer"
)

// adtsFrame returns a 48kHz stereo AAC-LC frame whose header claims the given length.
func adtsFrame(size, claimedLength int) []byte {
	frame := make([]byte, size)
	copy(frame, []byte{
		0xFF, 0xF1, 0x4C,
		0x80 | byte(claimedLength>>11),
		byte(claimedLength >> 3),
		byte(claimedLength<<5) | 0x1F,
		0xFC,
	})
	return frame
}

func TestSplitFrameWithTimingDropsDamagedData(t *testing.T) {
	valid := adtsFrame(100, 100)
	invalidRate := adtsFrame(100, 100)
	invalidRate[2] = 0x7C // sampling index 15

	tests := map[string]struct {
		data []byte
		want int
	}{
		"intact frames":                    {bytes.Join([][]byte{valid, valid}, nil), 2},
		"garbage before the first frame":   {bytes.Join([][]byte{{1, 2, 3}, valid}, nil), 1},
		"header only":                      {adtsFrame(7, 7), 1},
		"truncated frame":                  {bytes.Join([][]byte{valid, adtsFrame(50, 100)}, nil), 1},
		"sync word in the last 6 bytes":    {bytes.Join([][]byte{valid, valid[:6]}, nil), 1},
		"sync word only":                   {valid[:2], 0},
		"frame length of 0":                {bytes.Join([][]byte{valid, adtsFrame(50, 0)}, nil), 1},
		"frame length below the header":    {adtsFrame(50, 6), 0},
		"intact frame after a damaged one": {bytes.Join([][]byte{valid, adtsFrame(100, 8191), valid}, nil), 1},
		"invalid sample rate":              {bytes.Join([][]byte{valid, invalidRate, valid}, nil), 1},
		"empty":                            {nil, 0},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			s := multiplexer.NewAACFrameSplitter(zerolog.Nop(), time.Second)

			frames := s.SplitFrameWithTiming(tt.data, 0, 0)
			if len(frames) != tt.want {
				t.Fatalf("got %d frames, want %d", len(frames), tt.want)
			}
			for i, frame := range frames {
				if want := time.Duration(i) * 1024 * time.Second / 48000; frame.Header().Pts != want {
					t.Errorf("frame %d has PTS %s, want %s", i, frame.Header().Pts, want)
				}
			}

			if got := len(s.SplitFrameWithTiming(valid, 0, 0)); got != 1 {
				t.Errorf("got %d frames from intact data afterwards, want 1", got)
			}
		})
	}
}

func TestSplitFrameWithTimingResyncsAfterDamage(t *testing.T) {
	valid := adtsFrame(100, 100)

	tests := map[string][]byte{
		"truncated frame":   bytes.Join([][]byte{valid, adtsFrame(50, 100)}, nil),
		"damaged sync word": bytes.Join([][]byte{valid, make([]byte, 100), valid}, nil),
		"no sync word":      make([]byte, 100),
	}

	for name, damaged := range tests {
		t.Run(name, func(t *testing.T) {
			s := multiplexer.NewAACFrameSplitter(zerolog.Nop(), time.Second)
			s.SplitFrameWithTiming(valid, 0, 0)
			s.SplitFrameWithTiming(damaged, 21*time.Millisecond, 21*time.Millisecond)

			// Within the drift limit, so only the damage can cause the resync
			want := 500 * time.Millisecond
			frames := s.SplitFrameWithTiming(valid, want, want)
			if len(frames) != 1 {
				t.Fatalf("got %d frames, want 1", len(frames))
			}
			if got := frames[0].Header().Pts; got != want {
				t.Errorf("got PTS %s, want %s", got, want)
			}
		})
	}
}
