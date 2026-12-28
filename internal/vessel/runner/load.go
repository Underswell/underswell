package runner

import (
	"fmt"
	"os"

	"underswell/internal/vessel/wire"
)

// LoadConfig reads and checks the configuration file, filling the defaults of protocol 1.
func LoadConfig(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := wire.Decode(b, &c); err != nil {
		return Config{}, fmt.Errorf("runner: config %s: %w", path, err)
	}
	for _, d := range []struct {
		v   *int
		def int
	}{{&c.HeartbeatSeconds, 10}, {&c.ClaimWaitSeconds, wire.MaxWaitSeconds}, {&c.ExpiryMarginSeconds, 3600},
		{&c.GraceSeconds, 10}, {&c.BackoffCapSeconds, 30}, {&c.Retain, 3}} {
		if *d.v == 0 {
			*d.v = d.def
		}
	}
	if c.Lang == "" {
		c.Lang = "C.UTF-8"
	}
	return c, c.Check()
}
