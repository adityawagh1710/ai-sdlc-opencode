package outbound

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTestOverrideIsIgnoredOutsideTests(t *testing.T) {
	for _, c := range []struct{ raw, env string }{
		{"http://127.0.0.1:4010", ""},
		{"http://127.0.0.1:4010", "production"},
		{"http://127.0.0.1:4010", "development"},
		{"http://10.0.0.5:4010", "test"},
		{"http://169.254.169.254", "test"},
		{"https://api.themoviedb.org", "test"},
		{"http://evil.example", "test"},
		{"http://user:pw@127.0.0.1:4010", "test"},
		{"http://127.0.0.1:4010/path", "test"},
		{"http://127.0.0.1:4010/?x=1", "test"},
		{"file:///etc/passwd", "test"},
		{"%zz", "test"},
		{"", "test"},
	} {
		if _, _, ok := TestOverride(c.raw, c.env); ok {
			t.Errorf("TestOverride(%q, %q) applied", c.raw, c.env)
		}
	}
	for _, raw := range []string{"http://127.0.0.1:4010", "http://localhost:4010/", "http://[::1]:4010", "https://127.0.0.1:4443"} {
		if base, c, ok := TestOverride(raw, "test"); !ok || c == nil || base == "" {
			t.Errorf("TestOverride(%q, test) not applied", raw)
		}
	}
}

func TestTestOverrideClientReachesOnlyLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("fake")) }))
	defer srv.Close()
	base, c, ok := TestOverride(srv.URL, "test")
	if !ok {
		t.Fatal("override not applied")
	}
	res, err := c.Get(context.Background(), base+"/3/discover/movie", nil)
	if err != nil || string(res.Body) != "fake" {
		t.Fatalf("res=%v err=%v", res, err)
	}
	// The same client refuses other hosts and non-loopback addresses.
	if _, err := c.Get(context.Background(), "https://api.themoviedb.org/3/x", nil); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("other host: err = %v", err)
	}
	if err := c.checkDial("tcp", "8.8.8.8:443", nil); !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("public address: err = %v", err)
	}
	// Production clients still refuse plain http.
	if _, err := New("127.0.0.1").Get(context.Background(), srv.URL, nil); !errors.Is(err, ErrNotHTTPS) {
		t.Fatalf("production client: err = %v", err)
	}
}
