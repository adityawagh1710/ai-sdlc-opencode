package tmdb

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ott-tracker/internal/sources"
)

const extrasJSON = `{
 "overview": " A long synopsis. ", "popularity": 321.5,
 "poster_path": "/poster123.jpg", "backdrop_path": "/back_456.png",
 "credits": {"cast": [%s]},
 "videos": {"results": [
  {"key": "teaser01", "site": "YouTube", "type": "Teaser", "official": true},
  {"key": "fanmade01", "site": "YouTube", "type": "Trailer", "official": false},
  {"key": "vimeo0001", "site": "Vimeo", "type": "Trailer", "official": true},
  {"key": "dQw4w9WgXcQ", "site": "YouTube", "type": "Trailer", "official": true}
 ]}
}`

func castJSON(n int) string {
	parts := make([]string, n)
	for i := range n {
		parts[i] = fmt.Sprintf(`{"name":"Actor %d","order":%d}`, i, i)
	}
	return strings.Join(parts, ",")
}

func enrichFake(hits *atomic.Int32, body string, status int) *fakeTMDB {
	h := func(w http.ResponseWriter, r *http.Request) bool {
		hits.Add(1)
		if r.URL.Query().Get("append_to_response") != "credits,videos" {
			w.WriteHeader(http.StatusBadRequest)
			return true
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			return true
		}
		_, _ = w.Write([]byte(body))
		return true
	}
	return &fakeTMDB{override: map[string]func(http.ResponseWriter, *http.Request) bool{
		"/3/movie/101": h, "/3/tv/201": h,
	}}
}

func TestEnrichSkipsFreshTitles(t *testing.T) {
	var hits atomic.Int32
	a := newTestAdapter(t, enrichFake(&hits, fmt.Sprintf(extrasJSON, castJSON(3)), http.StatusOK))
	twoDaysAgo := testNow.Add(-48 * time.Hour)
	md, n, err := a.Enrich(context.Background(), []sources.EnrichRef{
		{TitleKey: "tmdb:movie:101", TMDBID: 101, TMDBType: "movie", RefreshedAt: &twoDaysAgo},
	}, testNow)
	if err != nil || len(md) != 0 || n != 0 || hits.Load() != 0 {
		t.Fatalf("fresh title: md=%v requests=%d hits=%d err=%v", md, n, hits.Load(), err)
	}
}

func TestEnrichNewAndStaleTitles(t *testing.T) {
	var hits atomic.Int32
	a := newTestAdapter(t, enrichFake(&hits, fmt.Sprintf(extrasJSON, castJSON(14)), http.StatusOK))
	eightDaysAgo := testNow.Add(-8 * 24 * time.Hour)
	md, n, err := a.Enrich(context.Background(), []sources.EnrichRef{
		{TitleKey: "tmdb:movie:101", TMDBID: 101, TMDBType: "movie"},
		{TitleKey: "tmdb:tv:201:s1", TMDBID: 201, TMDBType: "tv", RefreshedAt: &eightDaysAgo},
		{TitleKey: "tmdb:tv:201:s2", TMDBID: 201, TMDBType: "tv"},
		{TitleKey: "ours:x", TMDBID: 0, TMDBType: "movie"},
		{TitleKey: "bad", TMDBID: 5, TMDBType: "person"},
	}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	// One request for the film, one shared by both seasons.
	if n != 2 || hits.Load() != 2 || len(md) != 3 {
		t.Fatalf("requests=%d hits=%d metadata=%d", n, hits.Load(), len(md))
	}
	m := md[0]
	for _, x := range md {
		if x.TitleKey == "tmdb:movie:101" {
			m = x
		}
	}
	if m.PosterURL != "https://image.tmdb.org/t/p/w500/poster123.jpg" ||
		m.BackdropURL != "https://image.tmdb.org/t/p/w1280/back_456.png" ||
		m.TrailerURL != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" ||
		m.Synopsis != "A long synopsis." || m.Popularity != 321.5 || len(m.Cast) != 10 || m.Cast[0] != "Actor 0" {
		t.Fatalf("metadata = %+v", m)
	}
}

func TestEnrichRejectsUnsafeValues(t *testing.T) {
	var hits atomic.Int32
	body := `{"poster_path":"/../../evil.jpg","backdrop_path":"https://evil.example/x.jpg",
	 "videos":{"results":[{"key":"bad key<script>","site":"YouTube","type":"Trailer","official":true}]},
	 "credits":{"cast":[{"name":"  "},{"name":"Real Name"}]}}`
	a := newTestAdapter(t, enrichFake(&hits, body, http.StatusOK))
	md, _, err := a.Enrich(context.Background(), []sources.EnrichRef{{TitleKey: "k", TMDBID: 101, TMDBType: "movie"}}, testNow)
	if err != nil || len(md) != 1 {
		t.Fatalf("md=%v err=%v", md, err)
	}
	if md[0].PosterURL != "" || md[0].BackdropURL != "" || md[0].TrailerURL != "" || fmt.Sprint(md[0].Cast) != "[Real Name]" {
		t.Fatalf("unsafe values kept: %+v", md[0])
	}
}

func TestEnrichFailureLeavesTitleOut(t *testing.T) {
	var hits atomic.Int32
	a := newTestAdapter(t, enrichFake(&hits, "", http.StatusNotFound))
	md, n, err := a.Enrich(context.Background(), []sources.EnrichRef{{TitleKey: "k", TMDBID: 101, TMDBType: "movie"}}, testNow)
	if err != nil || len(md) != 0 || n != 1 {
		t.Fatalf("md=%v n=%d err=%v", md, n, err)
	}
	if md, n, err := New("").Enrich(context.Background(), []sources.EnrichRef{{TitleKey: "k", TMDBID: 1, TMDBType: "movie"}}, testNow); md != nil || n != 0 || err != nil {
		t.Fatal("unconfigured adapter must not enrich")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := a.Enrich(ctx, []sources.EnrichRef{{TitleKey: "k", TMDBID: 101, TMDBType: "movie"}}, testNow); err == nil {
		t.Fatal("cancelled enrich succeeded")
	}
}

func TestNeedsEnrichment(t *testing.T) {
	recent := testNow.Add(-MetadataMaxAge + time.Minute)
	old := testNow.Add(-MetadataMaxAge - time.Minute)
	if !NeedsEnrichment(nil, testNow) || NeedsEnrichment(&recent, testNow) || !NeedsEnrichment(&old, testNow) {
		t.Fatal("freshness rule")
	}
}
