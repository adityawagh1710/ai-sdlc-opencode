package api

import (
	"log"
	"os"

	"ott-tracker/internal/config"
)

// The Go routes share one process; in a container it refuses to start on bad
// secrets (config.Enforce, active only with REQUIRE_CONFIG=1).
func init() { config.Enforce(os.Getenv, log.Printf, os.Exit) }
