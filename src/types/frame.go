package types

import (
	"time"

	"github.com/yapingcat/gomedia/go-codec"
)

type FrameHeader struct {
	Cid codec.CodecID
	Pts time.Duration // Time since the start of the stream
	Dts time.Duration // Time since the start of the stream
}

type Frame interface {
	// Decommission frees the payload. The frame shouldn't be uses afterwards.
	Decommission()
	// Clone clones a frame.
	Clone() Frame
	// Header returns a pointer to the frame header.
	Header() *FrameHeader
	// Data returns the payload the frame holds. The frame stays the
	// owner of the data, i.e. modifying the returned data will also
	// modify the payload.
	Data() []byte
	// IsKeyFrame returns if the frame is a keyframe or not
	IsKeyFrame() bool
}

type FrameFormat int

const (
	FrameFormatUnknown FrameFormat = iota
	FrameFormatAnnexB
	FrameFormatAVCC
)

func (f FrameFormat) String() string {
	switch f {
	case FrameFormatAnnexB:
		return "FrameFormatAnnexB"
	case FrameFormatAVCC:
		return "FrameFormatAVCC"
	default:
		return "FrameFormatUnknown"
	}
}
