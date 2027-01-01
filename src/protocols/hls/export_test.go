package hls

import (
	"bytes"
	"time"

	"github.com/rs/zerolog"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

const (
	PublisherReconnectGrace = publisherReconnectGrace
	EndedPlaylistRetention  = endedPlaylistRetention
	PlaylistMinSegments     = playlistMinSegments
	TrackStallTimeout       = trackStallTimeout
	MaxSegmentOpenTime      = maxSegmentOpenTime
)

var (
	Validate             = validate
	Interleave           = interleave
	ErrPathNotAtRoot     = errPathNotAtRoot
	ErrPathNotStreamFile = errPathNotStreamFile
)

type (
	LivePlaylist = livePlaylist
	LiveStream   = liveStream
)

func NewLivePlaylist() *LivePlaylist {
	return newLivePlaylist()
}

func (p *LivePlaylist) AddSegment(duration time.Duration) uint64 {
	return p.addSegment(duration, nil)
}

func (p *LivePlaylist) MarkDiscontinuity() bool {
	return p.markDiscontinuity()
}

func (p *LivePlaylist) Rendered() string {
	return string(p.snapshot())
}

func (p *LivePlaylist) Filename(seq uint64) string {
	return p.filename(seq)
}

func (p *LivePlaylist) OldestSeq() uint64 {
	return p.segments[0].seq
}

// DiscontinuitySegments returns the data of every retained segment that follows a discontinuity.
func (p *LivePlaylist) DiscontinuitySegments() [][]byte {
	var data [][]byte
	for _, seg := range p.segments {
		if seg.discontinuity {
			data = append(data, seg.data)
		}
	}
	return data
}

func (s *Server) Stream() *LiveStream {
	return s.stream
}

func NewLiveStream() *LiveStream {
	return newLiveStream(zerolog.Nop())
}

func (s *LiveStream) BeginFeed() {
	s.beginFeed()
}

func (s *LiveStream) EndFeed() {
	s.endFeed()
}

func (s *LiveStream) AddSegment(duration time.Duration) uint64 {
	return s.addSegment(duration, nil)
}

func (s *LiveStream) Tick(now time.Time) {
	s.tick(now)
}

func (s *LiveStream) IdleSince() time.Time {
	s.mtx.RLock()
	defer s.mtx.RUnlock()
	return s.idleSince
}

// Playlist returns the current playlist, which a reset replaces.
func (s *LiveStream) Playlist() *LivePlaylist {
	s.mtx.RLock()
	defer s.mtx.RUnlock()
	return s.playlist
}

func (s *LiveStream) Ready() bool {
	select {
	case <-s.readyCh():
		return true
	default:
		return false
	}
}

// StartMonitor runs the monitor without a muxer, segments come from FinishSegment.
func (c *Connection) StartMonitor() {
	c.seg = newSegmenter(c.logger, nil, c.stream)
	c.stream.beginFeed()
	c.wg.Go(c.monitor)
}

func (c *Connection) FinishSegment(duration time.Duration) {
	c.mtx.Lock()
	defer c.mtx.Unlock()
	c.seg.current = &bytes.Buffer{}
	c.seg.finishSegment(c.seg.segmentStart + duration)
}

// StartSegmenter primes the muxer without parameter sets, frames come from WriteFrame.
func (c *Connection) StartSegmenter() error {
	return c.primeMuxer(nil, nil)
}

func (c *Connection) WriteFrame(frame types.Frame) {
	c.writeFrame(frame)
}

func (c *Connection) OpenSegmentBytes() int {
	c.mtx.RLock()
	defer c.mtx.RUnlock()
	if c.seg.current == nil {
		return 0
	}
	return c.seg.current.Len()
}
