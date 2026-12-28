package profiling

import "github.com/OverlayFox/VRC-Haven/src/types"

type Config struct {
	Port    int
	Address string
}

func (c *Config) Validate() error {
	return types.ValidatePort(c.Port)
}
