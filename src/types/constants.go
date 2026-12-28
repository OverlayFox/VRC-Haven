package types

import "time"

// ShutdownTimeout is how long a server's Close lets running responses finish before it cuts them off.
const ShutdownTimeout = time.Second

const (
	MaxPort = 65535

	// ADTSHeaderSize is the size of an AAC frame's header without the optional CRC.
	ADTSHeaderSize = 7
)
