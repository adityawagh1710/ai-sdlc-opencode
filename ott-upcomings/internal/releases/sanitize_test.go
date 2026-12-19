package releases

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"ott-tracker/internal/linkhosts"
)

func ptr(s string) *string { return &s }

func TestSafeURL(t *testing.T) {
	ok := map[string]string{
		URLImage:   "https://image.tmdb.org/t/p/w500/abc.jpg",
		URLTrailer: "https://www.youtube.com/watch?v=abc",
	}
	for kind, u := range ok {
		if got := SafeURL(kind, ptr(u)); got == nil || *got != u {
			t.Errorf("%s %q rejected", kind, u)
		}
	}
	if SafeURL(URLTrailer, ptr("https://youtu.be/abc")) == nil {
		t.Error("youtu.be rejected")
	}
	bad := []struct{ kind, u string }{
		{URLTrailer, "http://example.com/t"},
		{URLTrailer, "javascript:alert(1)"},
		{URLTrailer, "http://www.youtube.com/watch?v=abc"},
		{URLTrailer, "https://evil.example/watch"},
		{URLTrailer, "https://user:pass@www.youtube.com/x"},
		{URLTrailer, "https://www.youtube.com:8443/x"},
		{URLTrailer, "https://www.youtube.com.evil.example/x"},
		{URLTrailer, "//www.youtube.com/x"},
		{URLTrailer, "data:text/html,hi"},
		{URLImage, "https://image.tmdb.org/other/abc.jpg"},
		{URLImage, "https://www.youtube.com/t/p/abc.jpg"},
		{"unknown", "https://image.tmdb.org/t/p/a.jpg"},
		{URLImage, "%zz"},
	}
	for _, b := range bad {
		if got := SafeURL(b.kind, ptr(b.u)); got != nil {
			t.Errorf("%s %q accepted as %q", b.kind, b.u, *got)
		}
	}
	if SafeURL(URLImage, nil) != nil {
		t.Error("nil not nil")
	}
}

func TestSanitizeReferenceURL(t *testing.T) {
	valid := []string{
		"https://about.netflix.com/en/news/sample",
		"https://www.youtube.com/watch?v=abc",
		"https://variety.com/2026/tv/news/sample/",
	}
	for _, u := range valid {
		if got := sanitizeReferenceURL(ptr(u)); got == nil || *got != u {
			t.Errorf("valid reference URL %q rejected", u)
		}
	}
	bad := []string{
		"http://about.netflix.com/en/news/sample",
		"javascript:alert(1)",
		"https://evil.example/article",
		"https://user:pass@variety.com/article",
		"https://variety.com:8443/article",
		"https://variety.com.evil.example/article",
		"data:text/html,hi",
		"",
	}
	for _, u := range bad {
		if got := sanitizeReferenceURL(ptr(u)); got != nil {
			t.Errorf("unsafe reference URL %q accepted as %q", u, *got)
		}
	}
	if got := sanitizeReferenceURL(ptr("  https://variety.com/2026/news/1  ")); got == nil || *got != "https://variety.com/2026/news/1" {
		t.Errorf("trimmed valid reference URL failed: %v", got)
	}
	if sanitizeReferenceURL(nil) != nil {
		t.Error("nil not nil")
	}
}

func TestSanitizeReferenceURLProperty(t *testing.T) {
	allowedList := linkhosts.Hosts()
	allowedSet := make(map[string]bool, len(allowedList))
	for _, h := range allowedList {
		allowedSet[strings.ToLower(h)] = true
	}
	schemes := []string{"https", "http", "javascript", "data", "ftp", ""}
	hosts := append(allowedList, "evil.example", "variety.com.evil.example", "")
	rapid.Check(t, func(t *rapid.T) {
		var raw string
		if rapid.Bool().Draw(t, "structured") {
			raw = rapid.SampledFrom(schemes).Draw(t, "scheme") + "://" +
				rapid.SampledFrom([]string{"", "user:pass@"}).Draw(t, "user") +
				rapid.SampledFrom(hosts).Draw(t, "host") +
				rapid.SampledFrom([]string{"", ":8443"}).Draw(t, "port") +
				rapid.SampledFrom([]string{"/news/1", ""}).Draw(t, "path")
		} else {
			raw = rapid.String().Draw(t, "raw")
		}
		got := sanitizeReferenceURL(&raw)
		if got == nil {
			return
		}
		u, err := url.Parse(*got)
		if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Opaque != "" || !allowedSet[strings.ToLower(u.Hostname())] {
			t.Fatalf("unsafe reference output %q from %q", *got, raw)
		}
	})
}

// No sanitised output is ever non-https or off the allow-list.
func TestSafeURLProperty(t *testing.T) {
	schemes := []string{"https", "http", "javascript", "data", "ftp", ""}
	hosts := []string{"image.tmdb.org", "www.youtube.com", "youtu.be", "evil.example", "image.tmdb.org.evil.example", ""}
	rapid.Check(t, func(t *rapid.T) {
		var raw string
		if rapid.Bool().Draw(t, "structured") {
			raw = rapid.SampledFrom(schemes).Draw(t, "scheme") + "://" + rapid.SampledFrom(hosts).Draw(t, "host") +
				rapid.SampledFrom([]string{"/t/p/w500/x.jpg", "/watch?v=1", "", "/@x"}).Draw(t, "path")
		} else {
			raw = rapid.String().Draw(t, "raw")
		}
		kind := rapid.SampledFrom([]string{URLImage, URLTrailer}).Draw(t, "kind")
		got := SafeURL(kind, &raw)
		if got == nil {
			return
		}
		u, err := url.Parse(*got)
		if err != nil || u.Scheme != "https" || !allowedHosts[kind][strings.ToLower(u.Hostname())] || u.User != nil {
			t.Fatalf("unsafe output %q from %q", *got, raw)
		}
	})
}

func TestDeriveStatus(t *testing.T) {
	today := time.Date(2026, 12, 8, 18, 30, 0, 0, time.UTC) // 9 Dec 00:00 IST
	cases := []struct {
		stored, precision string
		at                *string
		want              string
	}{
		{"stale", "day", ptr("2027-01-01T00:00:00Z"), "stale"},
		{"upcoming", "day", ptr("2026-12-08T18:29:59Z"), "released"},
		{"upcoming", "day", ptr("2026-12-08T18:30:00Z"), "upcoming"},
		{"upcoming", "month", ptr("2026-11-30T18:30:00Z"), "upcoming"},
		{"upcoming", "tba", nil, "upcoming"},
		{"upcoming", "day", ptr("not-a-date"), "upcoming"},
	}
	for _, c := range cases {
		if got := DeriveStatus(c.stored, c.precision, c.at, today); got != c.want {
			t.Errorf("%+v = %s", c, got)
		}
	}
}
