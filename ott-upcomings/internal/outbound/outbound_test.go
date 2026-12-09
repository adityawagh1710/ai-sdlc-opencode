package outbound

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type counted struct {
	*httptest.Server
	hits atomic.Int32
}

func newServer(t *testing.T, h http.HandlerFunc) *counted {
	t.Helper()
	c := &counted{}
	c.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.hits.Add(1)
		h(w, r)
	}))
	t.Cleanup(c.Close)
	return c
}

// testClient trusts the httptest certificate and may dial loopback.
func testClient(srv *httptest.Server, allowLoopback bool, hosts ...string) *Client {
	tlsConfig := &tls.Config{RootCAs: srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs, MinVersion: tls.VersionTLS12}
	return newClient(hosts, tlsConfig, allowLoopback, true)
}

func TestAllowedHostSucceeds(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer abc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	c := testClient(srv.Server, true, "127.0.0.1")
	res, err := c.Get(context.Background(), srv.URL+"/3/x", http.Header{"Authorization": {"Bearer abc"}})
	if err != nil || res.Status != 200 || string(res.Body) != `{"ok":true}` {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestHostNotAllowed(t *testing.T) {
	srv := newServer(t, func(http.ResponseWriter, *http.Request) {})
	c := testClient(srv.Server, true, "api.themoviedb.org")
	if _, err := c.Get(context.Background(), srv.URL, nil); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("err = %v", err)
	}
	if srv.hits.Load() != 0 {
		t.Fatal("request reached a host that is not allowed")
	}
}

func TestHTTPSOnly(t *testing.T) {
	c := New("api.themoviedb.org")
	if _, err := c.Get(context.Background(), "http://api.themoviedb.org/3/x", nil); !errors.Is(err, ErrNotHTTPS) {
		t.Fatalf("err = %v", err)
	}
}

func TestNonDefaultPortRefused(t *testing.T) {
	c := New("api.themoviedb.org")
	if _, err := c.Get(context.Background(), "https://api.themoviedb.org:8443/3/x", nil); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("err = %v", err)
	}
}

func TestBadURL(t *testing.T) {
	c := New("api.themoviedb.org")
	if _, err := c.Get(context.Background(), "https://api.themoviedb.org/%zz", nil); err == nil {
		t.Fatal("bad URL accepted")
	}
}

func TestRedirectToOtherHostRefused(t *testing.T) {
	other := newServer(t, func(http.ResponseWriter, *http.Request) {})
	// Same machine, different host name: still another host.
	target := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target+"/steal", http.StatusFound)
	})
	c := testClient(srv.Server, true, "127.0.0.1", "localhost")
	if _, err := c.Get(context.Background(), srv.URL, nil); !errors.Is(err, ErrRedirect) {
		t.Fatalf("err = %v", err)
	}
	if other.hits.Load() != 0 {
		t.Fatal("redirect target was contacted")
	}

	evil := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/x", http.StatusMovedPermanently)
	})
	c = testClient(evil.Server, true, "127.0.0.1")
	if _, err := c.Get(context.Background(), evil.URL, nil); !errors.Is(err, ErrRedirect) {
		t.Fatalf("evil.example redirect: err = %v", err)
	}
}

func TestSameHostRedirectFollowedButCapped(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", http.StatusFound)
		case "/new":
			_, _ = w.Write([]byte("moved"))
		default:
			http.Redirect(w, r, r.URL.Path, http.StatusFound) // loops forever
		}
	})
	c := testClient(srv.Server, true, "127.0.0.1")
	res, err := c.Get(context.Background(), srv.URL+"/old", nil)
	if err != nil || string(res.Body) != "moved" {
		t.Fatalf("res=%v err=%v", res, err)
	}
	if _, err := c.Get(context.Background(), srv.URL+"/loop", nil); !errors.Is(err, ErrRedirect) {
		t.Fatalf("redirect loop: err = %v", err)
	}
}

func TestPrivateAddressRefusedAtDial(t *testing.T) {
	srv := newServer(t, func(http.ResponseWriter, *http.Request) {})
	c := testClient(srv.Server, false, "127.0.0.1") // host allowed, address not
	if _, err := c.Get(context.Background(), srv.URL, nil); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("err = %v", err)
	}
	if srv.hits.Load() != 0 {
		t.Fatal("loopback server was reached")
	}
}

func TestCheckDialBadAddress(t *testing.T) {
	c := New()
	for _, a := range []string{"no-port", "not-an-ip:443"} {
		if err := c.checkDial("tcp", a, nil); !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("%s: err = %v", a, err)
		}
	}
	if err := c.checkDial("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("public address refused: %v", err)
	}
}

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"8.8.8.8":                              true,
		"13.224.1.1":                           true,
		"2600:9000:2921:1a00:c:174a:c400:93a1": true,
		"10.1.2.3":                             false,
		"172.16.0.1":                           false,
		"192.168.1.1":                          false,
		"127.0.0.1":                            false,
		"::1":                                  false,
		"169.254.169.254":                      false,
		"fe80::1":                              false,
		"100.64.0.1":                           false,
		"0.0.0.0":                              false,
		"::":                                   false,
		"224.0.0.1":                            false,
		"::ffff:10.0.0.1":                      false,
		"fd00::1":                              false,
	} {
		if got := IsPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestBodyCap(t *testing.T) {
	size := MaxBodyBytes
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(make([]byte, size))
	})
	c := testClient(srv.Server, true, "127.0.0.1")
	res, err := c.Get(context.Background(), srv.URL, nil)
	if err != nil || len(res.Body) != MaxBodyBytes {
		t.Fatalf("exactly the cap: len=%d err=%v", len(res.Body), err)
	}
	size = MaxBodyBytes + 1
	if _, err := c.Get(context.Background(), srv.URL, nil); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("over the cap: err = %v", err)
	}
}

func TestTimeoutAndErrorsHideQuery(t *testing.T) {
	srv := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	c := testClient(srv.Server, true, "127.0.0.1")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := c.Get(ctx, srv.URL+"/3/discover?api_key=SECRETVALUE123", http.Header{"Authorization": {"Bearer SECRETTOKEN456"}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	msg := err.Error()
	if strings.Contains(msg, "SECRET") || strings.Contains(msg, "api_key") || !strings.Contains(msg, "/3/discover") {
		t.Fatalf("error leaks or lacks context: %q", msg)
	}
}

func TestConnectionFailureIsGeneric(t *testing.T) {
	srv := newServer(t, func(http.ResponseWriter, *http.Request) {})
	url := srv.URL
	srv.Close()
	c := testClient(srv.Server, true, "127.0.0.1")
	_, err := c.Get(context.Background(), url+"/x?token=abc", nil)
	if err == nil || strings.Contains(err.Error(), "token=abc") {
		t.Fatalf("err = %v", err)
	}
}

func TestLimitsMatchSpec(t *testing.T) {
	if Timeout != 10*time.Second || MaxBodyBytes != 5*1024*1024 {
		t.Fatal("limits drifted from specs/release-sync")
	}
}
