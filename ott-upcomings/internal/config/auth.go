// Package config loads and validates settings from the environment. Errors
// name the offending variable and never include its value.
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
)

// MinSecretLen is the minimum length of AUTH_SECRET, AUTH_SECRET_PREVIOUS and JOBS_TOKEN.
const MinSecretLen = 32

const (
	defaultAppURL    = "http://localhost:3000"
	defaultSMTPURL   = "smtp://localhost:1025"
	defaultEmailFrom = "OTT Tracker <no-reply@localhost>"
)

// ErrInvalid wraps every configuration error.
var ErrInvalid = errors.New("config: invalid")

// Auth holds what the auth, mail and account routes need.
type Auth struct {
	// AppOrigin is APP_URL reduced to scheme://host[:port], used by the CSRF Origin check.
	AppOrigin string
	// Secret is AUTH_SECRET (key id 1); PreviousSecret is accepted for verification only.
	Secret         []byte
	PreviousSecret []byte
	EmailFrom      string
	SMTPURL        string
	EmailAPIKey    string
	PrivacyContact string
}

func invalid(name, why string) error {
	return fmt.Errorf("%w: %s %s", ErrInvalid, name, why)
}

// LoadAuth reads the auth settings; the auth routes answer 503 while it fails.
func LoadAuth(getenv func(string) string) (Auth, error) {
	secret := getenv("AUTH_SECRET")
	if len(secret) < MinSecretLen {
		return Auth{}, invalid("AUTH_SECRET", fmt.Sprintf("must be at least %d bytes", MinSecretLen))
	}
	c := Auth{
		Secret:         []byte(secret),
		EmailFrom:      orDefault(getenv("EMAIL_FROM"), defaultEmailFrom),
		SMTPURL:        orDefault(getenv("SMTP_URL"), defaultSMTPURL),
		EmailAPIKey:    getenv("EMAIL_API_KEY"),
		PrivacyContact: getenv("PRIVACY_CONTACT_EMAIL"),
	}
	if prev := getenv("AUTH_SECRET_PREVIOUS"); prev != "" {
		if len(prev) < MinSecretLen || prev == secret {
			return Auth{}, invalid("AUTH_SECRET_PREVIOUS", "must be at least 32 bytes and differ from AUTH_SECRET")
		}
		c.PreviousSecret = []byte(prev)
	}
	if getenv("JOBS_TOKEN") == secret || getenv("SYNC_TOKEN") == secret {
		return Auth{}, invalid("AUTH_SECRET", "must not be reused as JOBS_TOKEN or SYNC_TOKEN")
	}
	origin, err := appOrigin(orDefault(getenv("APP_URL"), defaultAppURL))
	if err != nil {
		return Auth{}, err
	}
	c.AppOrigin = origin
	if _, err := mail.ParseAddress(c.EmailFrom); err != nil {
		return Auth{}, invalid("EMAIL_FROM", "is not an email address")
	}
	if u, err := url.Parse(c.SMTPURL); err != nil || (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Host == "" {
		return Auth{}, invalid("SMTP_URL", "must be smtp://host:port or smtps://host:port")
	}
	if c.PrivacyContact != "" {
		if _, err := mail.ParseAddress(c.PrivacyContact); err != nil {
			return Auth{}, invalid("PRIVACY_CONTACT_EMAIL", "is not an email address")
		}
	}
	return c, nil
}

// JobsToken returns JOBS_TOKEN, or "" (endpoint disabled) when it is shorter than MinSecretLen.
func JobsToken(getenv func(string) string) string {
	if t := getenv("JOBS_TOKEN"); len(t) >= MinSecretLen {
		return t
	}
	return ""
}

func appOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", invalid("APP_URL", "must be an absolute http(s) URL")
	}
	return u.Scheme + "://" + u.Host, nil
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
