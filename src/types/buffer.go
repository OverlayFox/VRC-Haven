package types

import (
	"context"
	"time"
)

type Buffer interface {
	Write(frame Frame) error
	Subscribe(ctx context.Context, ptsOffsetToLive time.Duration) ([]BufferOutput, error)
	IsReady() bool
	Close()
}

type SubBuffer interface {
	IsReady() bool
	Write(frame Frame) error
	SubscribePTS(ctx context.Context, desiredPTS time.Duration) ([]BufferOutput, error)
	SubscribeOffset(ctx context.Context, offsetToLive time.Duration) ([]BufferOutput, error)
	Cancel()
	Close()
}

// BufferType represents the type of a media stream.
type BufferType int

const (
	BufferTypeUnkown BufferType = iota
	BufferTypeVideo
	BufferTypeAudio
)

var mediaTypeToString = map[BufferType]string{
	BufferTypeUnkown: "unknown",
	BufferTypeVideo:  "video",
	BufferTypeAudio:  "audio",
}

func (mt BufferType) String() string {
	if s, ok := mediaTypeToString[mt]; ok {
		return s
	}
	return mediaTypeToString[BufferTypeUnkown]
}

type BufferOutput struct {
	Title    string
	Type     BufferType
	Channel  chan Frame
	StartPTS time.Duration // StartPTS is the PTS of the first frame in the channel, used for synchronization.
}
