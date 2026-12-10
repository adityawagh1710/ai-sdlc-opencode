package config

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

var secretC = strings.Repeat("c3", 16)

func TestValidate(t *testing.T) {
	good := map[string]string{"AUTH_SECRET": secretA, "SYNC_TOKEN": secretB, "JOBS_TOKEN": secretC}
	if err := Validate(envOf(good)); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	for name, tc := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"missing":   {map[string]string{"SYNC_TOKEN": secretB, "JOBS_TOKEN": secretC}, []string{"AUTH_SECRET is missing"}},
		"short":     {map[string]string{"AUTH_SECRET": secretA, "SYNC_TOKEN": "tiny-token-xyz", "JOBS_TOKEN": secretC}, []string{"SYNC_TOKEN is shorter than 32"}},
		"reused":    {map[string]string{"AUTH_SECRET": secretA, "SYNC_TOKEN": secretB, "JOBS_TOKEN": secretB}, []string{"SYNC_TOKEN and JOBS_TOKEN must differ"}},
		"all empty": {map[string]string{}, []string{"AUTH_SECRET is missing", "SYNC_TOKEN is missing", "JOBS_TOKEN is missing"}},
	} {
		t.Run(name, func(t *testing.T) {
			err := Validate(envOf(tc.env))
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("%q missing from %q", w, err)
				}
			}
			for _, v := range tc.env {
				if strings.Contains(err.Error(), v) {
					t.Errorf("error leaks a value: %q", err)
				}
			}
		})
	}
}

func TestEnforce(t *testing.T) {
	bad := map[string]string{"AUTH_SECRET": secretA, "SYNC_TOKEN": secretB, "JOBS_TOKEN": secretB}
	var logs []string
	code := -1
	logf := func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	exit := func(c int) { code = c }

	Enforce(envOf(bad), logf, exit) // REQUIRE_CONFIG unset: development keeps running
	if code != -1 || len(logs) != 0 {
		t.Fatalf("enforced without REQUIRE_CONFIG: code=%d logs=%v", code, logs)
	}

	bad["REQUIRE_CONFIG"] = "1"
	Enforce(envOf(bad), logf, exit)
	out := strings.Join(logs, "\n")
	if code != 1 || !strings.Contains(out, "SYNC_TOKEN and JOBS_TOKEN must differ") || strings.Contains(out, secretB) {
		t.Fatalf("code=%d logs=%q", code, out)
	}

	good := map[string]string{"AUTH_SECRET": secretA, "SYNC_TOKEN": secretB, "JOBS_TOKEN": secretC, "REQUIRE_CONFIG": "1"}
	code = -1
	Enforce(envOf(good), logf, exit)
	if code != -1 {
		t.Fatalf("valid config exited %d", code)
	}
}
