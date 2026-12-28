//go:build e2e

package e2e_test

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/haven"
	"github.com/OverlayFox/VRC-Haven/src/protocols/srt"
	"github.com/OverlayFox/VRC-Haven/src/report"
	"github.com/OverlayFox/VRC-Haven/src/types"
)

// TestEscortReportsReachFlagship dials a real escort into the flagship and checks its reports arrive over the encrypted SRT connection.
func TestEscortReportsReachFlagship(t *testing.T) {
	flagship := startServer(t)
	// The stream flowing to the escort lets its RTT settle to the loopback value, the short link that is hardest on the shutdown report
	publish(t, flagship)

	logs := &syncBuffer{}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("escort logs:\n%s", logs.String())
		}
	})
	logger := zerolog.New(logs).Level(zerolog.InfoLevel).With().Timestamp().Logger()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	escort, err := haven.NewHaven(ctx, logger, haven.Config{}, nil, testPassphrase, testStreamID)
	if err != nil {
		t.Fatalf("create escort haven: %v", err)
	}
	t.Cleanup(escort.Close)

	var srtConfig srt.Config
	srtConfig.SetDefaults()
	srtConfig.Address = "127.0.0.1"
	srtConfig.Port = freePort(t, "udp")
	srtConfig.StreamID = testStreamID
	srtConfig.Passphrase = testPassphrase
	srtServer, err := srt.New(ctx, logger, srtConfig, escort, nil)
	if err != nil {
		t.Fatalf("create escort SRT server: %v", err)
	}
	t.Cleanup(srtServer.Close)

	hlsAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(freePort(t, "tcp")))
	if err := srtServer.Dial(flagship.srtAddr, srt.EscortStreamID(testStreamID, hlsAddr), testPassphrase); err != nil {
		t.Fatalf("dial flagship: %v", err)
	}

	sender := report.NewSender(ctx, logger, escort.GetPublisher, func() types.Report {
		return types.Report{Viewers: 3, MaxUploadMbps: 150}
	})
	sender.Start()

	got := waitForEscortReport(t, flagship, func(r *types.ReportStatus) bool { return r.Kind == types.ReportKindStats })
	if got.Viewers != 3 || got.MaxUploadMbps != 150 || got.Stale {
		t.Fatalf("report = %+v, want 3 viewers, 150 Mbps and fresh", got)
	}

	time.Sleep(3 * time.Second) // let the escort's RTT estimate converge

	// Disconnecting right after Close like the escort binary does, the report must still have arrived
	sender.Close("e2e test done")
	cancel()

	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(flagship.logs.String(), `"reason":"e2e test done"`) {
		if time.Now().After(deadline) {
			t.Fatal("flagship never logged the escort's shutdown report")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func waitForEscortReport(t *testing.T, s *testServer, want func(*types.ReportStatus) bool) *types.ReportStatus {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, e := range s.haven.EscortStats() {
			if e.Report != nil && want(e.Report) {
				return e.Report
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("flagship never got the expected report, escorts: %+v", s.haven.EscortStats())
	return nil
}
