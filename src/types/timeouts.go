package types

import "time"

// ShutdownTimeout is how long a server's Close lets running responses finish before it cuts them off.
const ShutdownTimeout = time.Second
