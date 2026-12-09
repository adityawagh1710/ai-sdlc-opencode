package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
)

// TrustedProxies is a list of addresses or prefixes whose X-Forwarded-For
// header is believed. Behind Next.js the Go process always sees Next's
// loopback address as the peer, and Next keeps a client-supplied
// X-Forwarded-For unchanged, so loopback is NOT trusted by default: by
// default every request is keyed by the peer address.
type TrustedProxies []netip.Prefix

// ParseTrustedProxies parses a comma-separated list of IPs or CIDRs; invalid
// entries are ignored.
func ParseTrustedProxies(s string) TrustedProxies {
	var out TrustedProxies
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(part); err == nil {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

// Contains reports whether a is inside any trusted prefix.
func (t TrustedProxies) Contains(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range t {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientIP returns the client address for rate limiting. X-Forwarded-For is
// honoured only when the direct peer is trusted; it is then walked right to
// left, skipping trusted hops, and the first untrusted address is the client.
func ClientIP(r *http.Request, trusted TrustedProxies) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	if !trusted.Contains(peer) {
		return peer.String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		if !trusted.Contains(a) {
			return a.Unmap().String()
		}
	}
	return peer.String()
}

var (
	envTrustedOnce sync.Once
	envTrusted     TrustedProxies
)

// EnvTrustedProxies reads TRUSTED_PROXIES once per process.
func EnvTrustedProxies() TrustedProxies {
	envTrustedOnce.Do(func() { envTrusted = ParseTrustedProxies(os.Getenv("TRUSTED_PROXIES")) })
	return envTrusted
}
