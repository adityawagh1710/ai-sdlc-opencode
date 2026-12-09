package sources

import (
	"context"
	"testing"
	"time"

	"ott-tracker/internal/ist"

	"pgregory.net/rapid"
)

func TestSyncWindow(t *testing.T) {
	now := time.Date(2026, 12, 8, 19, 0, 0, 0, time.UTC) // 9 Dec 2026, 00:30 IST
	w := SyncWindow(now)
	if w.From.String() != "2026-12-02" || w.To.String() != "2027-03-09" {
		t.Fatalf("window = %s..%s", w.From, w.To)
	}
	if !w.Contains(w.From.Start()) || !w.Contains(w.To.AddDays(1).Start().Add(-time.Second)) {
		t.Error("window edges must be inclusive IST days")
	}
	if w.Contains(w.From.Start().Add(-time.Second)) || w.Contains(w.To.AddDays(1).Start()) {
		t.Error("instants outside the IST days must be excluded")
	}
	dec := ist.MonthStart(w.From.Start())
	mar := time.Date(2027, 3, 1, 0, 0, 0, 0, ist.Location).UTC()
	apr := time.Date(2027, 4, 1, 0, 0, 0, 0, ist.Location).UTC()
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, ist.Location).UTC()
	if !w.ContainsMonth(dec) || !w.ContainsMonth(mar) || w.ContainsMonth(apr) || w.ContainsMonth(nov) {
		t.Error("month overlap")
	}
}

// Any instant is inside the window exactly when its IST day is within [today-7, today+90].
func TestWindowProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		now := time.Unix(rapid.Int64Range(1.7e9, 2.2e9).Draw(rt, "now"), 0).UTC()
		at := now.Add(time.Duration(rapid.Int64Range(-300*24*3600, 300*24*3600).Draw(rt, "delta")) * time.Second)
		w := SyncWindow(now)
		days := ist.Today(now).DaysUntil(ist.DateOf(at))
		if w.Contains(at) != (days >= -7 && days <= 90) {
			rt.Fatalf("now=%s at=%s days=%d contains=%v", now, at, days, w.Contains(at))
		}
	})
}

func TestPacerRateAndConcurrency(t *testing.T) {
	p := NewPacer(50, 2)
	start := time.Now()
	for range 5 {
		if err := p.Do(context.Background(), func() error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	// 5 calls at 50/s need at least 4 intervals of 20 ms.
	if el := time.Since(start); el < 70*time.Millisecond {
		t.Fatalf("5 calls took %s, faster than the rate allows", el)
	}

	free := NewPacer(0, 1)
	block := make(chan struct{})
	go func() { _ = free.Do(context.Background(), func() error { <-block; return nil }) }()
	time.Sleep(20 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := free.Do(ctx, func() error { return nil }); err == nil {
		t.Fatal("a second call ran past the concurrency limit")
	}
	close(block)

	slow := NewPacer(1, 1)
	_ = slow.Do(context.Background(), func() error { return nil })
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel2()
	if err := slow.Do(ctx2, func() error { return nil }); err == nil {
		t.Fatal("cancellation while waiting for a rate slot was ignored")
	}
}
