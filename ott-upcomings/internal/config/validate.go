package config

import (
	"fmt"
	"strings"
)

// RequiredSecrets must each be at least MinSecretLen long and differ from one
// another in a deployed container (specs/local-deployment "Required configuration").
var RequiredSecrets = []string{"AUTH_SECRET", "SYNC_TOKEN", "JOBS_TOKEN"}

// Validate reports every missing, short or reused secret by variable name only.
// scripts/start.mjs applies the same rules in Node before the server starts.
func Validate(getenv func(string) string) error {
	var problems []string
	for _, name := range RequiredSecrets {
		switch v := getenv(name); {
		case v == "":
			problems = append(problems, name+" is missing")
		case len(v) < MinSecretLen:
			problems = append(problems, fmt.Sprintf("%s is shorter than %d characters", name, MinSecretLen))
		}
	}
	for i, a := range RequiredSecrets {
		for _, b := range RequiredSecrets[i+1:] {
			if v := getenv(a); v != "" && v == getenv(b) {
				problems = append(problems, a+" and "+b+" must differ")
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(problems, "; "))
}

// Enforce runs Validate when REQUIRE_CONFIG=1 (set by the container's start
// wrapper) and, on failure, logs the problem names and exits non-zero. Local
// development and tests leave REQUIRE_CONFIG unset and keep partial configs.
func Enforce(getenv func(string) string, logf func(string, ...any), exit func(int)) {
	if getenv("REQUIRE_CONFIG") != "1" {
		return
	}
	if err := Validate(getenv); err != nil {
		logf("config: refusing to start: %s", strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		exit(1)
	}
}
