package haven_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/datarhei/gosrt/packet"
	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/haven"
	"github.com/OverlayFox/VRC-Haven/src/report"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

type stubEscort struct {
	types.ConnectionSRT

	ctx     context.Context
	cancel  context.CancelFunc
	packets chan packet.Packet
	reports types.ReportChannel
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
func (s *stubEscort) GetLocation() types.Location   { return types.Location{} }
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
