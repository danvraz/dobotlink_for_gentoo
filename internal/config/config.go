// Package config holds application configuration.
package config

import (
	"time"
)

// Config is the application configuration.
type Config struct {
	// Bridge connection
	BridgeURL  string
	SerialPort string

	// Display
	DemoMode    bool
	RefreshRate time.Duration

	// Rendering
	RenderFPS int

	// Safety
	EnablePhysical bool // must be explicitly set to allow physical commands
}

// DefaultConfig returns a safe default configuration.
func DefaultConfig() Config {
	return Config{
		BridgeURL:   "ws://localhost:9090/",
		SerialPort:  "/dev/ttyACM0",
		DemoMode:    true, // safe default
		RefreshRate: 30 * time.Millisecond,
		RenderFPS:   24,
	}
}
