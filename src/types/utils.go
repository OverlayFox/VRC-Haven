package types

import (
	"fmt"
	"time"

	"github.com/rs/zerolog"
)

// ValidatePort accepts 0, which lets the system pick a port or means the port is not set.
func ValidatePort(port int) error {
	if port < 0 || port > MaxPort {
		return fmt.Errorf("invalid port: %d", port)
	}
	return nil
}

// NewDropLogger is for warnings that repeat on every frame or packet while a reader lags.
func NewDropLogger(logger zerolog.Logger) zerolog.Logger {
	return logger.Sample(&zerolog.BurstSampler{Burst: 1, Period: 5 * time.Second})
}

// NewSampledLogger is for problems that can repeat on every frame, but where the first few lines may differ.
func NewSampledLogger(logger zerolog.Logger) zerolog.Logger {
	return logger.Sample(&zerolog.BurstSampler{Burst: 5, Period: 10 * time.Second})
}
