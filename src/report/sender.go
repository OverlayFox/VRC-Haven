package report

import (
	"context"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	// maxShutdownWait caps how long Close waits for the shutdown report to arrive, well below Docker's 10s stop timeout.
	maxShutdownWait = 5 * time.Second
	// shutdownMargin covers gosrt's 10ms delivery tick on both ends, without it the shutdown can overtake the report on short links.
	shutdownMargin = 100 * time.Millisecond
)

// Sender sends an escort's reports to its flagship every Interval while it is connected.
type Sender struct {
	logger    zerolog.Logger
	errLogger zerolog.Logger

	upstream func() (types.ConnectionSRT, error)
	stats    func() types.Report

	wg     sync.WaitGroup
	ctx    context.Context
	cancel context.CancelFunc
}

// NewSender takes the connection to the flagship through upstream, since the escort dials a new one after every disconnect.
func NewSender(
	upstreamCtx context.Context,
	logger zerolog.Logger,
	upstream func() (types.ConnectionSRT, error),
	stats func() types.Report,
) *Sender {
	ctx, cancel := context.WithCancel(upstreamCtx)
	logger = logger.With().Str("component", "report").Logger()
	return &Sender{
		logger:    logger,
		errLogger: logger.Sample(&zerolog.BurstSampler{Burst: 1, Period: 10 * time.Second}),
		upstream:  upstream,
		stats:     stats,
		ctx:       ctx,
		cancel:    cancel,
	}
}

func (s *Sender) Start() {
	s.wg.Go(func() {
		ticker := time.NewTicker(Interval)
		defer ticker.Stop()

		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				conn, err := s.upstream()
				if err != nil {
					continue // not connected to the flagship
				}
				if err := s.send(conn, types.ReportKindStats, ""); err != nil {
					s.errLogger.Warn().Err(err).Msg("Failed to send report to flagship")
				}
			}
		}
	})
}

// Close stops the reports and tells the flagship why the escort stops.
// It blocks for up to maxShutdownWait, since the flagship only hands a packet on once the SRT latency passed and drops what it still holds when the escort goes away.
// The report is best effort: as the last packet it is never resent if lost, the flagship then sees the escort go stale instead.
func (s *Sender) Close(reason string) {
	s.cancel()
	s.wg.Wait()

	conn, err := s.upstream()
	if err != nil {
		return
	}
	if err := s.send(conn, types.ReportKindShutdown, reason); err != nil {
		s.logger.Warn().Err(err).Msg("Failed to send shutdown report to flagship")
		return
	}

	stats := conn.GetStats()
	wait := time.Duration((float64(stats.LatencyMs)+stats.RTTMs)*float64(time.Millisecond)) + shutdownMargin
	wait = min(wait, maxShutdownWait)
	s.logger.Info().Dur("wait", wait).Msg("Sent shutdown report to flagship, waiting for it to arrive")
	time.Sleep(wait)
}

func (s *Sender) send(conn types.ConnectionSRT, kind types.ReportKind, reason string) error {
	r := s.stats()
	r.Kind = kind
	r.Reason = reason
	return conn.Reports().Send(r)
}
