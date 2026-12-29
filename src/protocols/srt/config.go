package srt

import (
	"errors"
	"fmt"
	"strings"

	"github.com/OverlayFox/VRC-Haven/src/types"
)

type Config struct {
	Port    int
	Address string

	Passphrase string `required:"always"`
	StreamID   string `required:"always" koanf:"stream_id"`

	IsFlagship bool `koanf:"-"`

	// AcceptUnlocatedEscorts is set by the flagship in redirection-testing mode, where the distance to an escort does not matter.
	AcceptUnlocatedEscorts bool `koanf:"-"`
}

func (c *Config) Validate() error {
	if err := types.ValidatePort(c.Port); err != nil {
		return err
	}
	if strings.TrimSpace(c.StreamID) == "" {
		return errors.New("srt.StreamID is empty")
	}
	if strings.Contains(c.StreamID, ":") {
		return fmt.Errorf("srt.streamID '%q' contains `:` which is a forbidden character", c.StreamID)
	}

	if strings.TrimSpace(c.Passphrase) == "" {
		return errors.New("srt.Passphrase is empty")
	}
	if n := len(c.Passphrase); n < 10 || n > 79 {
		return fmt.Errorf("srt.Passphrase must be 10 to 79 characters, go '%d'", n)
	}
	return nil
}

func (c *Config) SetDefaults() {
	*c = Config{
		Port:     8890,
		Address:  "0.0.0.0",
		StreamID: "ingest",
	}
}
