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
	"github.com/yapingcat/gomedia/go-codec"

	"github.com/OverlayFox/VRC-Haven/src/multiplexer"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	videoPID uint16 = 256
	audioPID uint16 = 257
	otherPID uint16 = 258
)

type tsWriter struct {
	t     *testing.T
	buf   bytes.Buffer
	muxer *astits.Muxer
}

func newTSWriter(t *testing.T) *tsWriter {
	t.Helper()
	w := &tsWriter{t: t}
	w.muxer = astits.NewMuxer(context.Background(), &w.buf)
	for pid, streamType := range map[uint16]astits.StreamType{
		videoPID: astits.StreamTypeH264Video,
		audioPID: astits.StreamTypeAACAudio,
		otherPID: astits.StreamTypePrivateData,
	} {
		if err := w.muxer.AddElementaryStream(astits.PMTElementaryStream{ElementaryPID: pid, StreamType: streamType}); err != nil {
			t.Fatal(err)
		}
	}
	w.muxer.SetPCRPID(videoPID)
	return w
}

// tables returns the PAT and PMT.
func (w *tsWriter) tables() []byte {
	w.t.Helper()
	w.buf.Reset()
	if _, err := w.muxer.WriteTables(); err != nil {
		w.t.Fatal(err)
	}
	return bytes.Clone(w.buf.Bytes())
}

// pes returns the TS packets of one PES, without a PTS if pts is negative.
func (w *tsWriter) pes(pid uint16, streamID uint8, pts int64, data []byte) []byte {
	w.t.Helper()
	w.buf.Reset()
	header := &astits.PESOptionalHeader{MarkerBits: 2}
	if pts >= 0 {
		header.PTSDTSIndicator = astits.PTSDTSIndicatorOnlyPTS
		header.PTS = &astits.ClockReference{Base: pts}
	}
	_, err := w.muxer.WriteData(&astits.MuxerData{
		PID: pid,
		PES: &astits.PESData{Header: &astits.PESHeader{StreamID: streamID, OptionalHeader: header}, Data: data},
	})
	if err != nil {
		w.t.Fatal(err)
	}
	return bytes.Clone(w.buf.Bytes())
}

func (w *tsWriter) audio(pts int64) []byte {
	return w.pes(audioPID, 0xC0, pts, adtsFrame(100, 100))
}

// video returns two frames, the first one is only complete once the second one starts.
func (w *tsWriter) video(pts int64) []byte {
	nalu := []byte{0, 0, 0, 1, 0x41}
	return append(w.pes(videoPID, 0xE0, pts, nalu), w.pes(videoPID, 0xE0, pts+3000, nalu)...)
}

func startDemuxer(t *testing.T, outputCap int, waitForData bool) (chan packet.Packet, <-chan types.Frame, <-chan error) {
	t.Helper()
	demuxer := multiplexer.NewMpegTsDemuxer(t.Context(), zerolog.Nop(), multiplexer.Settings{
		InputBufferCap:  50,
		OutputBufferCap: outputCap,
		AudioDriftLimit: 20 * time.Millisecond,
		WaitForData:     waitForData,
	})
	t.Cleanup(demuxer.Close)
	pktChan := make(chan packet.Packet, 100)
	frames, errs := demuxer.StartDemuxer(pktChan)
	return pktChan, frames, errs
}

func sendTS(pktChan chan<- packet.Packet, data []byte) {
	p := packet.NewPacket(nil)
	p.SetData(data)
	pktChan <- p
}

func nextFrame(t *testing.T, frames <-chan types.Frame) types.Frame {
	t.Helper()
	select {
	case frame, ok := <-frames:
		if !ok {
			t.Fatal("demuxer stopped")
		}
		return frame
	case <-time.After(2 * time.Second):
		t.Fatal("demuxer produced no frame")
	}
	return nil
}

func TestDemuxerSkipsBadData(t *testing.T) {
	tests := map[string]func(w *tsWriter) []byte{
		"size not a multiple of 188": func(*tsWriter) []byte { return make([]byte, 100) },
		"missing sync byte":          func(*tsWriter) []byte { return make([]byte, 188) },
		"unsupported codec":          func(w *tsWriter) []byte { return w.pes(otherPID, 0xBD, 90_000, []byte("opus")) },
		"unsupported codec without PTS": func(w *tsWriter) []byte {
			return w.pes(otherPID, 0xBD, -1, []byte("opus"))
		},
		"video without PTS": func(w *tsWriter) []byte { return w.pes(videoPID, 0xE0, -1, []byte{0, 0, 0, 1, 0x41}) },
		"PES without optional header": func(w *tsWriter) []byte {
			return w.pes(audioPID, astits.StreamIDPaddingStream, -1, []byte("padding"))
		},
		"start code after a lost packet": func(w *tsWriter) []byte {
			fragment := w.pes(videoPID, 0xE0, 90_000, make([]byte, 1000))[188:]
			// Slice data that reads like a PES header with a PTS
			copy(fragment[4:], []byte{0, 0, 1, 0xE0, 0, 0, 0x80, 0x80, 5, 0x2F, 0xFF, 0xFF, 0xFF, 0xFF})
			// The next PES completes the fragment, and is skipped itself
			return append(fragment, w.pes(videoPID, 0xE0, -1, []byte{0, 0, 0, 1, 0x41})...)
		},
		"damaged PMT": func(w *tsWriter) []byte {
			tables := w.tables()
			tables[188+20] ^= 0xFF
			return tables
		},
	}

	for name, bad := range tests {
		t.Run(name, func(t *testing.T) {
			w := newTSWriter(t)
			pktChan, frames, _ := startDemuxer(t, 10, false)

			// Split, since guessing the packet size fails when the first read is a single TS packet
			tables := w.tables()
			sendTS(pktChan, tables[:188])
			sendTS(pktChan, tables[188:])
			sendTS(pktChan, w.audio(90_000))
			if frame := nextFrame(t, frames); frame.Header().Pts != time.Second {
				t.Fatalf("first frame has PTS %s, want 1s", frame.Header().Pts)
			}

			// Sent twice, a video PES is only complete once the next one starts
			sendTS(pktChan, bad(w))
			sendTS(pktChan, bad(w))
			sendTS(pktChan, w.audio(180_000))
			frame := nextFrame(t, frames)
			if frame.Header().Cid != codec.CODECID_AUDIO_AAC || frame.Header().Pts != 2*time.Second {
				t.Fatalf("got codec %v with PTS %s, want AAC with 2s", frame.Header().Cid, frame.Header().Pts)
			}
		})
	}
}

func TestDemuxerWaitsWhileOutputIsFull(t *testing.T) {
	const amount = 50
	w := newTSWriter(t)
	pktChan, frames, _ := startDemuxer(t, 1, false)

	sendTS(pktChan, w.tables())
	for i := range int64(amount) {
		sendTS(pktChan, w.audio(90_000*(i+1)))
	}
	time.Sleep(50 * time.Millisecond) // let the demuxer run into the full channel

	for i := range amount {
		if want := time.Duration(i+1) * time.Second; nextFrame(t, frames).Header().Pts != want {
			t.Fatalf("frame %d does not have PTS %s", i, want)
		}
	}
}

func TestDemuxerDropsPacketsWhenItFallsBehind(t *testing.T) {
	const (
		maxBacklog = 2 << 20
		amount     = 15_000
	)
	synctest.Test(t, func(t *testing.T) {
		w := newTSWriter(t)
		pktChan, frames, _ := startDemuxer(t, 1, false)

		sendTS(pktChan, w.tables())
		sentBytes := make([]int, 1, amount+1) // total after each frame, the muxer repeats the tables in between
		for i := range int64(amount) {
			data := w.audio(9000 * (i + 1))
			sentBytes = append(sentBytes, sentBytes[i]+len(data))
			sendTS(pktChan, data)
		}
		synctest.Wait()

		received := 0
		for len(frames) > 0 {
			if pts := (<-frames).Header().Pts; pts > amount*100*time.Millisecond {
				t.Fatal("a packet was accepted before half the backlog was read")
			}
			received++
			if received == 100 {
				sendTS(pktChan, w.audio(9000*(amount+1)))
			}
			synctest.Wait()
		}
		// The demuxer itself holds a few more packets than the backlog
		if backlog := sentBytes[received]; backlog < maxBacklog-1000 || backlog > maxBacklog+20_000 {
			t.Fatalf("got a backlog of %d of %d bytes, want about %d", backlog, sentBytes[amount], maxBacklog)
		}

		sendTS(pktChan, w.audio(9000*(amount+2)))
		if want := (amount + 2) * 100 * time.Millisecond; nextFrame(t, frames).Header().Pts != want {
			t.Fatalf("the demuxer did not recover with a frame at %s", want)
		}
	})
}

func TestDemuxerGivesUpWithoutUsableData(t *testing.T) {
	tests := map[string]struct {
		send func(w *tsWriter, second int) []byte
		want error
	}{
		"only damaged packets":   {func(*tsWriter, int) []byte { return make([]byte, 100) }, multiplexer.ErrNoUsableVideo},
		"only unsupported codec": {func(w *tsWriter, _ int) []byte { return w.pes(otherPID, 0xBD, 90_000, []byte("opus")) }, multiplexer.ErrNoUsableVideo},
		"only audio":             {func(w *tsWriter, second int) []byte { return w.audio(int64(second) * 90_000) }, multiplexer.ErrNoUsableVideo},
		"only video":             {func(w *tsWriter, second int) []byte { return w.video(int64(second) * 90_000) }, multiplexer.ErrNoUsableAudio},
		"negative clock": {func(w *tsWriter, second int) []byte {
			data := w.video(int64(second) * 90_000)
			if second == 0 {
				// Damaged timestamps that make the unwrapped clock go back by a full wrap
				for _, pts := range []int64{21, 50_000, 40_000} {
					data = append(data, w.audio(pts*90_000)...)
				}
			}
			return append(data, w.audio(int64(22+second)*90_000)...)
		}, multiplexer.ErrNoUsableVideo},
		"never any data": {func(*tsWriter, int) []byte { return nil }, multiplexer.ErrNoUsableVideo},
		"data stops": {func(w *tsWriter, second int) []byte {
			if second > 0 {
				return nil
			}
			return append(w.video(0), w.audio(0)...)
		}, multiplexer.ErrNoUsableVideo},
		"video stops": {func(w *tsWriter, second int) []byte {
			data := w.audio(int64(second) * 90_000)
			if second == 0 {
				data = append(data, w.video(0)...)
			}
			return data
		}, multiplexer.ErrNoUsableVideo},
		"audio stops": {func(w *tsWriter, second int) []byte {
			data := w.video(int64(second) * 90_000)
			if second == 0 {
				data = append(data, w.audio(0)...)
			}
			return data
		}, multiplexer.ErrNoUsableAudio},
		"usable frames every 4s": {func(w *tsWriter, second int) []byte {
			if second%4 == 0 {
				pts := int64(second) * 90_000
				return append(w.video(pts), w.audio(pts)...)
			}
			return make([]byte, 100)
		}, nil},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				w := newTSWriter(t)
				pktChan, _, errs := startDemuxer(t, 100, false)
				start := time.Now()
				time.Sleep(500 * time.Millisecond) // send between the demuxer's checks

				for second := range 20 {
					if data := tt.send(w, second); data != nil {
						sendTS(pktChan, w.tables())
						sendTS(pktChan, data)
					}
					time.Sleep(time.Second)
					select {
					case err := <-errs:
						if tt.want == nil || !errors.Is(err, tt.want) {
							t.Fatalf("demuxer gave up after %s: %v, want %v", time.Since(start), err, tt.want)
						}
						if took := time.Since(start); took < 5*time.Second || took > 7*time.Second {
							t.Fatalf("demuxer gave up after %s, want about 5s", took)
						}
						return
					default:
					}
				}
				if tt.want != nil {
					t.Fatal("demuxer never gave up")
				}
			})
		})
	}
}

func TestDemuxerWaitsForTheFirstData(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pktChan, _, errs := startDemuxer(t, 100, true)
		time.Sleep(time.Minute)
		select {
		case err := <-errs:
			t.Fatalf("demuxer gave up before the first data: %v", err)
		default:
		}

		sendTS(pktChan, newTSWriter(t).tables())
		time.Sleep(6 * time.Second)
		select {
		case err := <-errs:
			if !errors.Is(err, multiplexer.ErrNoUsableVideo) {
				t.Fatalf("demuxer gave up with %v, want %v", err, multiplexer.ErrNoUsableVideo)
			}
		default:
			t.Fatal("demuxer did not give up after the first data")
		}
	})
}
