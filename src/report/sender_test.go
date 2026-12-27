package report_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/report"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

// wire hands every write to the test as one packet, like an SRT connection does for writes up to one payload.
type wire chan []byte

func (w wire) Write(b []byte) (int, error) {
	w <- bytes.Clone(b)
	return len(b), nil
}

type stubUpstream struct {
	types.ConnectionSRT

	reports types.ReportChannel
	stats   types.SRTStats
}

func (s stubUpstream) Reports() types.ReportChannel { return s.reports }
func (s stubUpstream) GetStats() types.SRTStats     { return s.stats }

func newSender(t *testing.T, conn types.ConnectionSRT) *report.Sender {
	t.Helper()
	upstream := func() (types.ConnectionSRT, error) {
		if conn == nil {
			return nil, types.ErrPublisherNotFound
		}
		return conn, nil
	}
	stats := func() types.Report { return types.Report{Viewers: 5, MaxUploadMbps: 100} }
	return report.NewSender(t.Context(), zerolog.Nop(), upstream, stats)
}

func receive(t *testing.T, w wire) types.Report {
	t.Helper()
	select {
	case data := <-w:
		r, err := report.Decode(data)
		if err != nil {
			t.Fatalf("Decode: %v", err)
		}
		return r
	case <-time.After(3 * report.Interval):
		t.Fatal("no report was sent")
		return types.Report{}
	}
}

func TestSenderSendsStats(t *testing.T) {
	w := make(wire, 4)
	sender := newSender(t, stubUpstream{reports: report.NewChannel(w)})
	sender.Start()

	got := receive(t, w)
	sender.Close("test")

	want := types.Report{Kind: types.ReportKindStats, Viewers: 5, MaxUploadMbps: 100}
	if got != want {
		t.Fatalf("report = %+v, want %+v", got, want)
	}
}

func TestSenderCloseSendsShutdown(t *testing.T) {
	w := make(wire, 4)
	sender := newSender(t, stubUpstream{reports: report.NewChannel(w), stats: types.SRTStats{LatencyMs: 50, RTTMs: 10}})

	start := time.Now()
	sender.Close("maintenance")
	if waited := time.Since(start); waited < 160*time.Millisecond {
		t.Fatalf("Close returned after %v, before the report could arrive", waited)
	}

	got := receive(t, w)
	if got.Kind != types.ReportKindShutdown || got.Reason != "maintenance" || got.Viewers != 5 {
		t.Fatalf("report = %+v, want a shutdown with the reason and stats", got)
	}
}

func TestSenderWithoutUpstream(t *testing.T) {
	sender := newSender(t, nil)
	sender.Start()

	done := make(chan struct{})
	go func() {
		sender.Close("test")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close blocked without a connection to the flagship")
	}
}

func TestSenderStopsAfterClose(t *testing.T) {
	w := make(wire, 8)
	sender := newSender(t, stubUpstream{reports: report.NewChannel(w)})
	sender.Start()
	sender.Close("test")

	if got := receive(t, w); got.Kind != types.ReportKindShutdown {
		t.Fatalf("first report after Close = %q, want shutdown", got.Kind)
	}
	select {
	case data := <-w:
		r, _ := report.Decode(data)
		t.Fatalf("report %+v sent after Close", r)
	case <-time.After(report.Interval + 100*time.Millisecond):
	}
}
