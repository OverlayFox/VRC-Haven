package types

import "errors"

var (
	ErrBufferNotReady = errors.New("buffer not ready")

	ErrHavenClosed = errors.New("haven is closed")

	ErrPublisherAlreadyExists = errors.New("publisher already exists")
	ErrPublisherNotFound      = errors.New("publisher not found")
)
