package releases

import (
	"context"
	"net/url"
	"testing"
)

func TestTitleIDsFilterAndSummaries(t *testing.T) {
	f := standard(t)
	ctx := context.Background()
	q, _ := ParseList(url.Values{})
	q.TitleIDs = []int64{f.id["s5"], f.id["s4"]}
	res, err := List(ctx, f.s.Reader, q, now)
	// s4 is released, so only the upcoming s5 is listed.
	if err != nil || res.Total != 1 || res.Items[0].ID != f.id["s5"] {
		t.Fatalf("filtered list: total=%d %v %v", res.Total, names(res), err)
	}
	q.TitleIDs = []int64{}
	if res, _ := List(ctx, f.s.Reader, q, now); res.Total != 0 || len(res.Items) != 0 {
		t.Fatalf("empty id list matched %d", res.Total)
	}
	sums, err := Summaries(ctx, f.s.Reader, []int64{f.id["s4"], f.id["m1"], 999999}, now)
	if err != nil || len(sums) != 2 {
		t.Fatalf("summaries: %d %v", len(sums), err)
	}
	if s := sums[f.id["s4"]]; len(s.Releases) != 1 || s.Releases[0].Status != "released" || s.Genres[0] != "comedy" {
		t.Fatalf("released title summary: %+v", s)
	}
	if s := sums[f.id["m1"]]; len(s.Releases) != 2 || len(s.Languages) != 2 {
		t.Fatalf("two-platform summary: %+v", s)
	}
	if out, err := Summaries(ctx, f.s.Reader, nil, now); err != nil || len(out) != 0 {
		t.Fatalf("no ids: %v %v", out, err)
	}
}
