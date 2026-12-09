package config

import (
	"errors"
	"strings"
	"testing"
)

// Low-entropy stand-ins, so secret scanners don't mistake them for real keys.
var (
	secretA = strings.Repeat("a1", 16)
	secretB = strings.Repeat("b2", 16)
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadAuthDefaults(t *testing.T) {
	c, err := LoadAuth(envOf(map[string]string{"AUTH_SECRET": secretA}))
	if err != nil {
		t.Fatal(err)
	}
	if c.AppOrigin != "http://localhost:3000" || c.SMTPURL != "smtp://localhost:1025" {
		t.Errorf("defaults: %+v", c)
	}
	if string(c.Secret) != secretA || c.PreviousSecret != nil || c.EmailFrom == "" {
		t.Errorf("secrets or sender: %+v", c)
	}
}

func TestLoadAuthReadsEveryVariable(t *testing.T) {
	c, err := LoadAuth(envOf(map[string]string{
		"APP_URL":               "https://ott.example.com/some/path",
		"AUTH_SECRET":           secretA,
		"AUTH_SECRET_PREVIOUS":  secretB,
		"EMAIL_FROM":            "OTT Tracker <codes@example.com>",
		"SMTP_URL":              "smtp://mail.internal:2525",
		"EMAIL_API_KEY":         "key",
		"PRIVACY_CONTACT_EMAIL": "privacy@example.com",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.AppOrigin != "https://ott.example.com" || string(c.PreviousSecret) != secretB ||
		c.EmailFrom != "OTT Tracker <codes@example.com>" || c.SMTPURL != "smtp://mail.internal:2525" ||
		c.EmailAPIKey != "key" || c.PrivacyContact != "privacy@example.com" {
		t.Errorf("loaded: %+v", c)
	}
}

func TestLoadAuthRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"missing secret":       {},
		"short secret":         {"AUTH_SECRET": "too-short"},
		"short previous":       {"AUTH_SECRET": secretA, "AUTH_SECRET_PREVIOUS": "short"},
		"previous equals":      {"AUTH_SECRET": secretA, "AUTH_SECRET_PREVIOUS": secretA},
		"relative app url":     {"AUTH_SECRET": secretA, "APP_URL": "localhost:3000"},
		"ftp app url":          {"AUTH_SECRET": secretA, "APP_URL": "ftp://example.com"},
		"bad sender":           {"AUTH_SECRET": secretA, "EMAIL_FROM": "not an address"},
		"bad smtp url":         {"AUTH_SECRET": secretA, "SMTP_URL": "http://localhost:1025"},
		"bad privacy contact":  {"AUTH_SECRET": secretA, "PRIVACY_CONTACT_EMAIL": "nobody"},
		"secret reused as job": {"AUTH_SECRET": secretA, "JOBS_TOKEN": secretA},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := LoadAuth(envOf(env))
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
			// Errors name the variable, never its value.
			for _, v := range env {
				if len(v) >= 8 && strings.Contains(err.Error(), v) {
					t.Errorf("error leaks a value: %v", err)
				}
			}
		})
	}
}

func TestJobsToken(t *testing.T) {
	if JobsToken(envOf(map[string]string{"JOBS_TOKEN": "short"})) != "" {
		t.Error("a short jobs token must disable the endpoint")
	}
	if JobsToken(envOf(map[string]string{"JOBS_TOKEN": secretB})) != secretB {
		t.Error("a valid jobs token was not returned")
	}
}
