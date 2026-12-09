// Package linkhosts holds the allow-list of hosts for curated reference links.
// link-hosts.json is the single source of truth: the Go curated-data validator
// embeds it, and the web UI imports the same file.
package linkhosts

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"strings"
)

//go:embed link-hosts.json
var raw []byte

var hosts = mustLoad(raw)

func mustLoad(b []byte) map[string]bool {
	var f struct {
		Hosts []string `json:"hosts"`
	}
	if err := json.Unmarshal(b, &f); err != nil || len(f.Hosts) == 0 {
		panic("linkhosts: link-hosts.json is invalid")
	}
	m := make(map[string]bool, len(f.Hosts))
	for _, h := range f.Hosts {
		m[strings.ToLower(h)] = true
	}
	return m
}

// Allowed reports whether raw is an absolute https URL, without credentials or
// an explicit port, on an allow-listed host.
func Allowed(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" || u.Host == "" {
		return false
	}
	return hosts[strings.ToLower(u.Hostname())]
}

// Hosts returns the allow-listed hosts (for tests and docs).
func Hosts() []string {
	out := make([]string, 0, len(hosts))
	for h := range hosts {
		out = append(out, h)
	}
	return out
}
