// Package outbound is the only way sync code reaches the network. Requests go
// over HTTPS to allow-listed hosts only, never follow a redirect to another
// host, never connect to private, loopback or link-local addresses, time out
// after 10 s and read at most 5 MB of body. Errors name only host and path.
package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Limits from specs/release-sync "Restricted outbound calls".
const (
	Timeout      = 10 * time.Second
	MaxBodyBytes = 5 << 20
	maxRedirects = 5
)

var (
	ErrHostNotAllowed = errors.New("outbound: host not allowed")
	ErrNotHTTPS       = errors.New("outbound: only https is allowed")
	ErrRedirect       = errors.New("outbound: redirect to another host refused")
	ErrBlockedAddress = errors.New("outbound: destination address not allowed")
	ErrBodyTooLarge   = errors.New("outbound: response body too large")
)

// TestOverride returns a base URL and a client for a local fake API server,
// for end-to-end tests. It applies only when nodeEnv is "test" and raw is an
// http(s) URL whose host is 127.0.0.1, ::1 or localhost; the client can reach
// nothing but loopback addresses. Anything else returns ok=false, so a stray
// TMDB_BASE_URL outside tests is ignored.
func TestOverride(raw, nodeEnv string) (base string, c *Client, ok bool) {
	if nodeEnv != "test" || raw == "" {
		return "", nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return "", nil, false
	}
	host := strings.ToLower(u.Hostname())
	if ip, err := netip.ParseAddr(host); (err != nil || !ip.IsLoopback()) && host != "localhost" {
		return "", nil, false
	}
	c = newClient([]string{host}, nil, true, true)
	c.loopbackOnly = true
	return u.Scheme + "://" + u.Host, c, true
}

// Response is a fully read, size-capped response.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// Client sends requests to a fixed set of hosts.
type Client struct {
	allowed map[string]bool
	http    *http.Client
	// Set only by tests in this package, so httptest servers work.
	allowLoopback bool
	anyPort       bool
	// Set only by TestOverride: plain http to loopback fakes, and nothing else.
	loopbackOnly bool
}

// New returns a client restricted to the given host names (no ports).
func New(allowedHosts ...string) *Client {
	return newClient(allowedHosts, nil, false, false)
}

func newClient(hosts []string, tlsConfig *tls.Config, allowLoopback, anyPort bool) *Client {
	c := &Client{allowed: map[string]bool{}, allowLoopback: allowLoopback, anyPort: anyPort}
	for _, h := range hosts {
		c.allowed[strings.ToLower(h)] = true
	}
	dialer := &net.Dialer{Timeout: Timeout, Control: c.checkDial}
	transport := &http.Transport{
		Proxy:                 nil, // direct only, so the address check sees the real destination
		DialContext:           dialer.DialContext,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   Timeout,
		ResponseHeaderTimeout: Timeout,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
	}
	c.http = &http.Client{Timeout: Timeout, Transport: transport, CheckRedirect: c.checkRedirect}
	return c
}

func (c *Client) checkURL(scheme, host string) error {
	if scheme != "https" && (!c.loopbackOnly || scheme != "http") {
		return ErrNotHTTPS
	}
	if !c.allowed[strings.ToLower(host)] {
		return fmt.Errorf("%w: %s", ErrHostNotAllowed, host)
	}
	return nil
}

func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return ErrRedirect
	}
	if !strings.EqualFold(req.URL.Hostname(), via[0].URL.Hostname()) || req.URL.Scheme != via[0].URL.Scheme {
		return ErrRedirect
	}
	return nil
}

// checkDial runs after DNS resolution, on the address actually dialled, so a
// name that resolves to an internal address (or is rebound to one) is refused.
func (c *Client) checkDial(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return ErrBlockedAddress
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return ErrBlockedAddress
	}
	if c.loopbackOnly && !ip.IsLoopback() {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, ip)
	}
	if c.allowLoopback && ip.IsLoopback() {
		return nil
	}
	if !IsPublic(ip) {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, ip)
	}
	return nil
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// IsPublic reports whether ip is a globally routable unicast address.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsValid() && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() && !ip.IsMulticast() && !ip.IsUnspecified() && !cgnat.Contains(ip)
}

// Do sends req and reads at most MaxBodyBytes of the response body.
func (c *Client) Do(req *http.Request) (*Response, error) {
	if err := c.checkURL(req.URL.Scheme, req.URL.Hostname()); err != nil {
		return nil, err
	}
	if p := req.URL.Port(); p != "" && p != "443" && !c.anyPort {
		return nil, fmt.Errorf("%w: port %s", ErrHostNotAllowed, p)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, wrap(req, err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxBodyBytes+1))
	if err != nil {
		return nil, wrap(req, err)
	}
	if len(body) > MaxBodyBytes {
		return nil, wrap(req, ErrBodyTooLarge)
	}
	return &Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

// Get builds and sends a GET with the given headers.
func (c *Client) Get(ctx context.Context, rawURL string, header http.Header) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errors.New("outbound: bad request URL")
	}
	for k, v := range header {
		req.Header[k] = v
	}
	return c.Do(req)
}

// wrap reduces err to host and path, never the query string or headers.
func wrap(req *http.Request, err error) error {
	var known error
	for _, e := range []error{ErrRedirect, ErrBlockedAddress, ErrBodyTooLarge, context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, e) {
			known = e
			break
		}
	}
	if known == nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			known = context.DeadlineExceeded
		} else {
			known = errors.New("request failed")
		}
	}
	return fmt.Errorf("outbound: %s%s: %w", req.URL.Host, req.URL.EscapedPath(), known)
}
