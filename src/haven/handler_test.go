package haven_test

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/asticode/go-astits"
	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/haven"
	"github.com/OverlayFox/VRC-Haven/src/multiplexer"
	"github.com/OverlayFox/VRC-Haven/src/report"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

type stubEscort struct {
	types.ConnectionSRT

	ctx     context.Context
	cancel  context.CancelFunc
	packets chan packet.Packet
	reports types.ReportChannel

	location types.Location
}

func newStubEscort(t *testing.T) *stubEscort {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	return &stubEscort{ctx: ctx, cancel: cancel, packets: make(chan packet.Packet, 8), reports: report.NewChannel(nil)}
}

func (s *stubEscort) GetAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4(203, 0, 113, 7), Port: 40123}
}
func (s *stubEscort) GetType() types.ConnectionType { return types.ConnectionTypeEscort }
func (s *stubEscort) GetCtx() context.Context       { return s.ctx }
func (s *stubEscort) GetLogger() zerolog.Logger     { return zerolog.Nop() }
func (s *stubEscort) GetLocation() types.Location   { return s.location }
func (s *stubEscort) GetAdvertisedAddr() string     { return "203.0.113.7:8080" }
func (s *stubEscort) GetStats() types.SRTStats      { return types.SRTStats{} }
func (s *stubEscort) Read() chan packet.Packet      { return s.packets }
func (s *stubEscort) Reports() types.ReportChannel  { return s.reports }
func (s *stubEscort) Close()                        { s.cancel() }

func (s *stubEscort) send(t *testing.T, data []byte) {
	t.Helper()
	p := packet.NewPacket(nil)
	p.SetData(data)
	s.packets <- p
}

func newHaven(t *testing.T, escort *stubEscort) types.Haven {
	t.Helper()
	h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.AddConnection(escort); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		close(escort.packets)
		h.Close()
	})
	return h
}

// waitForReport polls EscortStats until the only escort's report matches want.
func waitForReport(t *testing.T, h types.Haven, want func(*types.ReportStatus) bool) *types.ReportStatus {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		stats := h.EscortStats()
		if len(stats) != 1 {
			t.Fatalf("EscortStats has %d escorts, want 1", len(stats))
		}
		if r := stats[0].Report; r != nil && want(r) {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("escort report = %+v, never matched", stats[0].Report)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func encode(t *testing.T, r types.Report) []byte {
	t.Helper()
	data, err := report.Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEscortReportsReachEscortStats(t *testing.T) {
	escort := newStubEscort(t)
	h := newHaven(t, escort)

	if r := h.EscortStats()[0].Report; r != nil {
		t.Fatalf("report = %+v before the escort sent one", r)
	}

	escort.send(t, []byte("damaged"))
	escort.send(t, encode(t, types.Report{Kind: types.ReportKindStats, Viewers: 12, MaxUploadMbps: 300}))
	got := waitForReport(t, h, func(r *types.ReportStatus) bool { return r.Viewers == 12 })
	if got.MaxUploadMbps != 300 || got.Stale {
		t.Fatalf("report = %+v, want 300 Mbps and fresh", got)
	}

	escort.send(t, encode(t, types.Report{Kind: types.ReportKindShutdown, Viewers: 12, Reason: "maintenance"}))
	waitForReport(t, h, func(r *types.ReportStatus) bool {
		return r.Kind == types.ReportKindShutdown && r.Reason == "maintenance"
	})
}

type stubPublisher struct {
	*stubEscort

	connType types.ConnectionType
	reading  chan struct{} // closed on Read, which the haven only calls once the demuxer runs
}

func newStubPublisher(t *testing.T) *stubPublisher {
	t.Helper()
	return &stubPublisher{stubEscort: newStubEscort(t), connType: types.ConnectionTypePublisher, reading: make(chan struct{})}
}

func (s *stubPublisher) GetType() types.ConnectionType { return s.connType }

func (s *stubPublisher) Read() chan packet.Packet {
	close(s.reading)
	return s.packets
}

type stubLocator struct{}

func (stubLocator) GetLocation(net.Addr) (types.Location, error) {
	return types.Location{Latitude: 52.5, Longitude: 13.4}, nil
}

func TestPublisherCanReconnectAfterClosestEscortLookup(t *testing.T) {
	h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true, PublicAddress: "203.0.113.1"}, stubLocator{}, "passphrase", "ingest")
	if err != nil {
		t.Fatal(err)
	}

	first, second := newStubPublisher(t), newStubPublisher(t)
	if err := h.AddConnection(first); err != nil {
		t.Fatal(err)
	}
	if escort := h.GetClosestEscort(types.Location{Latitude: 48.1, Longitude: 11.6}); escort != nil {
		t.Fatalf("closest escort = %v, want none", escort)
	}
	<-first.reading
	first.Close()

	// AddConnection blocks forever if the lookup leaked its lock, so it must not run on the test's goroutine.
	reconnected := make(chan error, 1)
	go func() {
		for {
			err := h.AddConnection(second)
			if !errors.Is(err, types.ErrPublisherAlreadyExists) {
				reconnected <- err
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()

	select {
	case err := <-reconnected:
		if err != nil {
			t.Fatal(err)
		}
		h.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("publisher could not reconnect")
	}
}

// loopbackLocator only knows the loopback address, which localhost resolves to.
type loopbackLocator struct{}

func (loopbackLocator) GetLocation(addr net.Addr) (types.Location, error) {
	if ip, ok := addr.(*net.IPAddr); !ok || !ip.IP.IsLoopback() {
		return types.Location{}, errors.New("ip not found in database")
	}
	return types.Location{Latitude: 52.5, Longitude: 13.4}, nil
}

func TestGetClosestEscort(t *testing.T) {
	const (
		located   = "127.0.0.1"
		hostname  = "localhost"
		unlocated = "203.0.113.1"
	)
	munich := types.Location{Latitude: 48.1, Longitude: 11.6}
	newYork := types.Location{Latitude: 40.7, Longitude: -74}

	tests := []struct {
		name          string
		publicAddress string
		escorts       []types.Location
		viewer        types.Location
		want          int // index into escorts, -1 when the flagship serves the viewer
	}{
		{name: "closest escort", publicAddress: located, escorts: []types.Location{newYork, munich}, viewer: munich, want: 1},
		{name: "flagship is closest", publicAddress: located, escorts: []types.Location{newYork}, viewer: munich, want: -1},
		{name: "flagship behind a hostname", publicAddress: hostname, escorts: []types.Location{newYork, munich}, viewer: munich, want: 1},
		{name: "unlocated flagship without escorts", publicAddress: unlocated, viewer: munich, want: -1},
		{name: "unlocated flagship with escorts", publicAddress: unlocated, escorts: []types.Location{newYork, munich}, viewer: munich, want: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true, PublicAddress: tt.publicAddress}, loopbackLocator{}, "passphrase", "ingest")
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			if err := h.AddConnection(newStubPublisher(t)); err != nil {
				t.Fatal(err)
			}

			escorts := make([]*stubEscort, len(tt.escorts))
			for i, location := range tt.escorts {
				escorts[i] = newStubEscort(t)
				escorts[i].location = location
				defer close(escorts[i].packets)
				if err := h.AddConnection(escorts[i]); err != nil {
					t.Fatal(err)
				}
			}

			var want types.ConnectionSRT
			if tt.want >= 0 {
				want = escorts[tt.want]
			}
			if got := h.GetClosestEscort(tt.viewer); got != want {
				t.Fatalf("closest escort = %v, want %v", got, want)
			}
		})
	}
}

func TestGetFirstEscort(t *testing.T) {
	h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	if got := h.GetFirstEscort(); got != nil {
		t.Fatalf("first escort = %v, want none", got)
	}
	first, second := newStubEscort(t), newStubEscort(t)
	for _, escort := range []*stubEscort{first, second} {
		defer close(escort.packets)
		if err := h.AddConnection(escort); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.GetFirstEscort(); got != first {
		t.Fatalf("first escort = %v, want the one that connected first", got)
	}
}

func TestPublisherDisconnectsRightAfterConnecting(t *testing.T) {
	h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	// The disconnect only sometimes beats the demuxer's start, so it takes many attempts to hit.
	for range 500 {
		publisher := newStubPublisher(t)
		publisher.Close()
		for {
			err := h.AddConnection(publisher)
			if err == nil {
				break
			}
			if !errors.Is(err, types.ErrPublisherAlreadyExists) {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Microsecond)
		}
	}
}

func TestPublisherConnectsWhileHavenCloses(t *testing.T) {
	// The publisher only sometimes lands in the middle of Close, so it takes many attempts to hit.
	for range 500 {
		h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
		if err != nil {
			t.Fatal(err)
		}

		added := make(chan error, 1)
		go func() { added <- h.AddConnection(newStubPublisher(t)) }()
		h.Close()

		if err := <-added; err != nil && !errors.Is(err, types.ErrHavenClosed) {
			t.Fatal(err)
		}
		if _, err := h.GetPublisher(); !errors.Is(err, types.ErrPublisherNotFound) {
			t.Fatalf("GetPublisher after Close = %v, want ErrPublisherNotFound", err)
		}
		if err := h.AddConnection(newStubPublisher(t)); !errors.Is(err, types.ErrHavenClosed) {
			t.Fatalf("AddConnection after Close = %v, want ErrHavenClosed", err)
		}
	}
}

func TestPublisherWithoutUsableDataIsDisconnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		h, err := haven.NewHaven(t.Context(), zerolog.New(&logs), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		publisher := newStubPublisher(t)
		if err := h.AddConnection(publisher); err != nil {
			t.Fatal(err)
		}

		for range 10 {
			publisher.send(t, []byte("damaged"))
			time.Sleep(time.Second)
			if publisher.ctx.Err() != nil {
				synctest.Wait()
				if _, err := h.GetPublisher(); !errors.Is(err, types.ErrPublisherNotFound) {
					t.Fatalf("GetPublisher after the disconnect = %v, want ErrPublisherNotFound", err)
				}
				if !strings.Contains(logs.String(), multiplexer.ErrNoUsableVideo.Error()) {
					t.Fatalf("the reason for the disconnect is not logged:\n%s", logs.String())
				}
				if err := h.PublisherRejection(1); err != nil {
					t.Fatalf("missing data is not an encoder setting, but the next publisher is rejected: %v", err)
				}
				return
			}
		}
		t.Fatal("publisher is still connected")
	})
}

func TestOnlyAnEscortMayWaitForTheFirstData(t *testing.T) {
	tests := map[types.ConnectionType]bool{
		types.ConnectionTypePublisher:        true,
		types.ConnectionTypePublishingEscort: false,
	}

	for connType, wantDisconnect := range tests {
		t.Run(connType.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, err := haven.NewHaven(t.Context(), zerolog.Nop(), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
				if err != nil {
					t.Fatal(err)
				}
				defer h.Close()
				publisher := newStubPublisher(t)
				publisher.connType = connType
				if err := h.AddConnection(publisher); err != nil {
					t.Fatal(err)
				}

				time.Sleep(4900 * time.Millisecond)
				if publisher.ctx.Err() != nil {
					t.Fatal("disconnected before 5s")
				}
				time.Sleep(200 * time.Millisecond)
				if got := publisher.ctx.Err() != nil; got != wantDisconnect {
					t.Fatalf("disconnected after 5s without data = %t, want %t", got, wantDisconnect)
				}
			})
		})
	}
}

// newTestStream returns a function that muxes one video and one audio frame for the given second.
func newTestStream(t *testing.T) func(second int) []byte {
	t.Helper()
	var stream bytes.Buffer
	muxer := astits.NewMuxer(t.Context(), &stream)
	for pid, streamType := range map[uint16]astits.StreamType{256: astits.StreamTypeH264Video, 257: astits.StreamTypeAACAudio} {
		if err := muxer.AddElementaryStream(astits.PMTElementaryStream{ElementaryPID: pid, StreamType: streamType}); err != nil {
			t.Fatal(err)
		}
	}
	muxer.SetPCRPID(256)
	frames := map[uint16][]byte{
		256: {0, 0, 0, 1, 0x65, 0x88},
		257: {0xFF, 0xF1, 0x4C, 0x80, 0x01, 0x1F, 0xFC, 0x21, 0x10}, // ADTS, 48 kHz stereo
	}
	return func(second int) []byte {
		stream.Reset()
		if _, err := muxer.WriteTables(); err != nil {
			t.Fatal(err)
		}
		for pid, data := range frames {
			if _, err := muxer.WriteData(&astits.MuxerData{PID: pid, PES: &astits.PESData{
				Header: &astits.PESHeader{StreamID: 0xE0, OptionalHeader: &astits.PESOptionalHeader{
					MarkerBits:      2,
					PTSDTSIndicator: astits.PTSDTSIndicatorOnlyPTS,
					PTS:             &astits.ClockReference{Base: int64(second+1) * 90_000},
				}},
				Data: data,
			}}); err != nil {
				t.Fatal(err)
			}
		}
		return bytes.Clone(stream.Bytes())
	}
}

func TestPublisherWithUnsupportedCodecIsDisconnected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		h, err := haven.NewHaven(t.Context(), zerolog.New(zerolog.SyncWriter(&logs)), haven.Config{IsFlagship: true}, nil, "passphrase", "ingest")
		if err != nil {
			t.Fatal(err)
		}
		defer h.Close()
		publisher := newStubPublisher(t)
		if err := h.AddConnection(publisher); err != nil {
			t.Fatal(err)
		}

		var tables bytes.Buffer
		muxer := astits.NewMuxer(t.Context(), &tables)
		if err := muxer.AddElementaryStream(astits.PMTElementaryStream{ElementaryPID: 256, StreamType: astits.StreamTypeH265Video}); err != nil {
			t.Fatal(err)
		}
		muxer.SetPCRPID(256)
		for range 2 {
			if _, err := muxer.WriteTables(); err != nil {
				t.Fatal(err)
			}
		}
		publisher.send(t, tables.Bytes())
		synctest.Wait()

		if publisher.ctx.Err() == nil {
			t.Fatal("publisher is still connected")
		}
		if got := logs.String(); !strings.Contains(got, `"level":"error"`) || !strings.Contains(got, multiplexer.ErrUnsupportedCodec.Error()) {
			t.Fatalf("the reason for the disconnect is not logged as an error:\n%s", got)
		}
		for range 2 { // the second time is a resent handshake
			if err := h.PublisherRejection(1); !errors.Is(err, multiplexer.ErrUnsupportedCodec) {
				t.Fatalf("rejection for the next publisher = %v, want %v", err, multiplexer.ErrUnsupportedCodec)
			}
		}
		if err := h.PublisherRejection(2); err != nil {
			t.Fatalf("the publisher after that is rejected too: %v", err)
		}

		active := h.Errors()
		if len(active) != 1 || !strings.Contains(active[0].Message, multiplexer.ErrUnsupportedCodec.Error()) {
			t.Fatalf("active errors = %+v, want the unsupported codec", active)
		}
		// An escort may wait for data, which says nothing about the stream
		next := newStubPublisher(t)
		next.connType = types.ConnectionTypePublishingEscort
		if err := h.AddConnection(next); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		if len(h.Errors()) != 1 {
			t.Fatal("the error was cleared without a stream")
		}

		streamTS := newTestStream(t)
		for second := range 20 {
			next.send(t, streamTS(second))
			synctest.Wait()
			if second == 14 && len(h.Errors()) != 1 {
				t.Fatal("the error was cleared before the next stream proved to work")
			}
			time.Sleep(time.Second)
		}
		if next.ctx.Err() != nil {
			t.Fatal("the working stream was disconnected")
		}
		if active := h.Errors(); len(active) != 0 {
			t.Fatalf("active errors = %+v after the next stream ran for 20s, want none", active)
		}
	})
}
