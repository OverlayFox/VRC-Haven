package haven

import (
	"errors"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

type Config struct {
	PublicAddress string `koanf:"public_address"`
	PublicPort    int    `koanf:"public_port"`

	FlagshipAddress string `koanf:"flagship_address" required:"escort"`
	FlagshipPort    int    `koanf:"flagship_port"`

	IsFlagship bool `koanf:"-"`
}

func (c *Config) Validate() error {
	if err := types.ValidatePort(c.PublicPort); err != nil {
		return err
	}
	if !c.IsFlagship {
		if c.FlagshipAddress == "" {
			return errors.New("flagship address is required")
		}
		if err := types.ValidatePort(c.FlagshipPort); err != nil {
			return err
		}
	}
	return nil
}

func (c *Config) SetDefaults() {
	*c = Config{
		FlagshipPort: 8890,
	}
}
