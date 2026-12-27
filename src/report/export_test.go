package report

import (
	"time"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	MaxSize    = maxSize
	Version    = version
	StaleAfter = staleAfter
)

var Header = header

// LatestAt returns c's latest report as seen at the time the last one arrived plus after.
func LatestAt(c types.ReportChannel, after time.Duration) *types.ReportStatus {
	ch := c.(*channel) //nolint:forcetypeassert // only channels from NewChannel are passed
	ch.mtx.Lock()
	receivedAt := ch.receivedAt
	ch.mtx.Unlock()
	return ch.latestAt(receivedAt.Add(after))
}
