package releases

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// setBackdrop stores a raw backdrop URL (nil clears it) on one fixture title.
func (f *fx) setBackdrop(key string, raw *string) {
	f.t.Helper()
	if _, err := f.s.Writer.ExecContext(context.Background(), "UPDATE titles SET backdrop_url = ? WHERE id = ?", raw, f.id[key]); err != nil {
		f.t.Fatal(err)
	}
}

// itemByID returns the listed summary with id, failing when it is not listed.
func itemByID(t testing.TB, r ListResult, id int64) TitleSummary {
	t.Helper()
	for _, it := range r.Items {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("title %d not listed", id)
	return TitleSummary{}
}

// List items carry the title's own backdrop, sanitised like the detail endpoint's, and null without one.
func TestSummariesCarryTheBackdrop(t *testing.T) {
	f := standard(t)
	backdrop := "https://image.tmdb.org/t/p/w1280/b.jpg"
	f.setBackdrop("m1", &backdrop)
	f.setBackdrop("s5", nil)
	res := f.list("")
	if got := itemByID(t, res, f.id["m1"]).BackdropURL; got == nil || *got != backdrop {
		t.Fatalf("m1 backdrop: %v", got)
	}
	if got := itemByID(t, res, f.id["s5"]).BackdropURL; got != nil {
		t.Fatalf("s5 backdrop: want nil, got %q", *got)
	}
	body, err := json.Marshal(itemByID(t, res, f.id["s5"]))
	if err != nil || !strings.Contains(string(body), `"backdrop_url":null`) {
		t.Fatalf("json %s, %v", body, err)
	}
}

// Unsafe stored backdrops are returned as null, in lists and in Summaries.
func TestUnsafeBackdropsAreNull(t *testing.T) {
	f := standard(t)
	for _, raw := range []string{"http://image.tmdb.org/t/p/w1280/b.jpg", "https://evil.example/t/p/w1280/b.jpg", "javascript:alert(1)"} {
		f.setBackdrop("m1", &raw)
		if got := itemByID(t, f.list(""), f.id["m1"]).BackdropURL; got != nil {
			t.Fatalf("%q listed as %q", raw, *got)
		}
		sums, err := Summaries(context.Background(), f.s.Reader, []int64{f.id["m1"]}, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := sums[f.id["m1"]].BackdropURL; got != nil {
			t.Fatalf("%q summarised as %q", raw, *got)
		}
	}
}

// A listed backdrop is always null or an https image.tmdb.org /t/p/ URL, whatever is stored.
func TestListedBackdropProperty(t *testing.T) {
	f := standard(t)
	schemes := []string{"https", "http", "javascript", "data", ""}
	hosts := []string{"image.tmdb.org", "evil.example", "image.tmdb.org.evil.example", ""}
	rapid.Check(t, func(rt *rapid.T) {
		raw := rapid.SampledFrom(schemes).Draw(rt, "scheme") + "://" + rapid.SampledFrom(hosts).Draw(rt, "host") +
			rapid.SampledFrom([]string{"/t/p/w1280/x.jpg", "/x.jpg", ""}).Draw(rt, "path")
		if rapid.Bool().Draw(rt, "freeform") {
			raw = rapid.String().Draw(rt, "raw")
		}
		f.setBackdrop("m1", &raw)
		got := itemByID(t, f.list(""), f.id["m1"]).BackdropURL
		if got != nil && !strings.HasPrefix(*got, "https://image.tmdb.org/t/p/") {
			rt.Fatalf("unsafe backdrop %q from %q", *got, raw)
		}
	})
}
