package hls

import (
	"fmt"
	"math"
	"time"
)

type Config struct {
	Port    int
	Address string

	IsFlagship bool `koanf:"-"`

	ReadTimeout    time.Duration `koanf:"read_timeout"`
	ReadQueueSize  int           `koanf:"read_queue_size"`
	WriteTimeout   time.Duration `koanf:"write_timeout"`
	WriteQueueSize int           `koanf:"write_queue_size"`

	// MaxUploadMbps is what an escort can upload to its viewers, reported to the flagship. 0 means not set.
	MaxUploadMbps float64 `koanf:"max_upload_mbps"`
}

func (c *Config) Validate() error {
	if c.Port < 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if !(c.MaxUploadMbps >= 0) || math.IsInf(c.MaxUploadMbps, 0) {
		return fmt.Errorf("invalid max upload: %v Mbps", c.MaxUploadMbps)
	}

	return nil
}

func (c *Config) SetDefaults() {
	*c = Config{
		Port:    8080,
		Address: "0.0.0.0",

		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,

		ReadQueueSize:  8192,
		WriteQueueSize: 8192,
	}
}
