// Package auth implements passwordless sign-in: email normalisation, one-time
// codes, abuse limits, sessions and the CSRF guard (design of add-passwordless-accounts).
package auth

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Errors returned for invalid input; the API maps them to 400 codes.
var (
	ErrInvalidEmail       = errors.New("auth: invalid email")
	ErrInvalidDisplayName = errors.New("auth: invalid display name")
)

const (
	maxEmailLen       = 254
	maxLocalLen       = 64
	maxLabelLen       = 63
	maxDisplayNameLen = 40
)

// NormalizeEmail trims and lowercases an address, then accepts it only if it
// has one @, an ASCII dot-atom local part of at most 64 characters, and a
// domain of valid DNS labels containing a dot, 254 characters in all.
func NormalizeEmail(raw string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(raw))
	if len(e) > maxEmailLen {
		return "", ErrInvalidEmail
	}
	local, domain, ok := strings.Cut(e, "@")
	if !ok || strings.Contains(domain, "@") || !validLocal(local) || !validDomain(domain) {
		return "", ErrInvalidEmail
	}
	return e, nil
}

// atext from RFC 5322, lowercase only (input is already lowercased).
const atext = "abcdefghijklmnopqrstuvwxyz0123456789!#$%&'*+/=?^_`{|}~-"

func validLocal(s string) bool {
	if s == "" || len(s) > maxLocalLen {
		return false
	}
	for part := range strings.SplitSeq(s, ".") {
		if part == "" || strings.Trim(part, atext) != "" {
			return false
		}
	}
	return true
}

func validDomain(s string) bool {
	if !strings.Contains(s, ".") {
		return false
	}
	for label := range strings.SplitSeq(s, ".") {
		if label == "" || len(label) > maxLabelLen || label[0] == '-' || label[len(label)-1] == '-' ||
			strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			return false
		}
	}
	return true
}

// urlLike matches schemes, www. and bare domains with a common top-level domain.
var urlLike = regexp.MustCompile(`(?i)[a-z][a-z0-9+.-]*://|\bwww\.|\b[a-z0-9-]+\.(com|net|org|in|io|co|me|app|dev|xyz|ly|info|biz|site|online|link)\b`)

// NormalizeDisplayName trims a display name; "" means none. It rejects names
// over 40 characters or containing a URL, < or >, or control and invisible
// formatting characters (which could hide text or reorder it).
func NormalizeDisplayName(raw string) (string, error) {
	n := strings.TrimSpace(raw)
	if n == "" {
		return "", nil
	}
	if !utf8.ValidString(n) || utf8.RuneCountInString(n) > maxDisplayNameLen || strings.ContainsAny(n, "<>") || urlLike.MatchString(n) {
		return "", ErrInvalidDisplayName
	}
	for _, r := range n {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return "", ErrInvalidDisplayName
		}
	}
	return n, nil
}
