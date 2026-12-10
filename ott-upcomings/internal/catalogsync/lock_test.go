package catalogsync

import (
	"context"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestLockClaimHeartbeatRelease(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	ok, prev, err := Claim(ctx, s.Writer, 1, testNow)
	if !ok || prev != nil || err != nil {
		t.Fatalf("first claim: %v %v %v", ok, prev, err)
	}
	if ok, _, _ := Claim(ctx, s.Writer, 2, testNow.Add(time.Minute)); ok {
		t.Fatal("a held lock was granted twice")
	}
	// Heartbeats keep it past the original expiry.
	if ok, err := Heartbeat(ctx, s.Writer, 1, testNow.Add(9*time.Minute)); !ok || err != nil {
		t.Fatalf("heartbeat: %v %v", ok, err)
	}
	if ok, _, _ := Claim(ctx, s.Writer, 2, testNow.Add(12*time.Minute)); ok {
		t.Fatal("lock taken while its holder was heartbeating")
	}
	if ok, _ := Heartbeat(ctx, s.Writer, 2, testNow); ok {
		t.Fatal("a non-holder extended the lock")
	}
	if err := Release(ctx, s.Writer, 1); err != nil {
		t.Fatal(err)
	}
	if ok, prev, _ := Claim(ctx, s.Writer, 3, testNow.Add(13*time.Minute)); !ok || prev != nil {
		t.Fatalf("claim after release: %v %v", ok, prev)
	}
}

func TestCrashedRunIsTakenOver(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	if ok, _, _ := Claim(ctx, s.Writer, 7, testNow); !ok {
		t.Fatal("claim")
	}
	// No heartbeat: 10 minutes later the lock is free and the dead holder is reported.
	if ok, _, _ := Claim(ctx, s.Writer, 8, testNow.Add(LockTTL-time.Second)); ok {
		t.Fatal("taken over before expiry")
	}
	ok, prev, err := Claim(ctx, s.Writer, 8, testNow.Add(LockTTL))
	if !ok || prev == nil || *prev != 7 || err != nil {
		t.Fatalf("takeover: %v %v %v", ok, prev, err)
	}
}

func TestFresh(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	if f, err := Fresh(ctx, s.Writer, testNow); f || err != nil {
		t.Fatal("empty history is not fresh")
	}
	insert := func(status string, finished time.Time, errText any) {
		if _, err := s.Writer.Exec("INSERT INTO sync_runs (mode, status, started_at, finished_at, error) VALUES ('full', ?, ?, ?, ?)",
			status, ts(finished), ts(finished), errText); err != nil {
			t.Fatal(err)
		}
	}
	insert("failed", testNow.Add(-time.Hour), "tmdb: down")
	insert("success", testNow.Add(-31*time.Hour), nil)
	insert("partial", testNow.Add(-25*time.Hour), nil)
	if f, _ := Fresh(ctx, s.Writer, testNow); f {
		t.Fatal("runs older than 20 h (and a recent failure) must not count as fresh")
	}
	insert("partial", testNow.Add(-2*time.Hour), "tmdb: 503 Service Unavailable")
	if f, _ := Fresh(ctx, s.Writer, testNow); f {
		t.Fatal("a recent partial run with a source error must not count as fresh")
	}
	insert("partial", testNow.Add(-3*time.Hour), nil)
	if f, _ := Fresh(ctx, s.Writer, testNow); !f {
		t.Fatal("3 h old partial run without an error counts as fresh")
	}
	if _, err := s.Writer.Exec("DELETE FROM sync_runs WHERE status = 'partial'"); err != nil {
		t.Fatal(err)
	}
	insert("success", testNow.Add(-19*time.Hour), nil)
	if f, _ := Fresh(ctx, s.Writer, testNow); !f {
		t.Fatal("19 h old success counts as fresh")
	}
	_ = s.Close()
	if _, err := Fresh(ctx, s.Writer, testNow); err == nil {
		t.Fatal("closed DB accepted")
	}
	if _, _, err := Claim(ctx, s.Writer, 1, testNow); err == nil {
		t.Fatal("closed DB accepted")
	}
	if _, err := Heartbeat(ctx, s.Writer, 1, testNow); err == nil {
		t.Fatal("closed DB accepted")
	}
}

// However claims interleave, the lock never has two live holders at once.
func TestLockNeverTwoHoldersProperty(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	base := testNow
	round := 0
	rapid.Check(t, func(rt *rapid.T) {
		round++
		// Each check starts from a free lock, far after the previous one.
		now := base.Add(time.Duration(round) * 24 * time.Hour)
		claimants := rapid.IntRange(2, 8).Draw(rt, "claimants")
		offsets := rapid.SliceOfN(rapid.IntRange(0, 25), claimants, claimants).Draw(rt, "minutes")
		var mu sync.Mutex
		var wg sync.WaitGroup
		type grant struct {
			id int64
			at time.Time
		}
		var grants []grant
		for i, m := range offsets {
			id := int64(round*100 + i)
			at := now.Add(time.Duration(m) * time.Minute)
			wg.Add(1)
			go func() {
				defer wg.Done()
				ok, _, err := Claim(ctx, s.Writer, id, at)
				if err != nil {
					rt.Error(err)
					return
				}
				if ok {
					mu.Lock()
					grants = append(grants, grant{id, at})
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		// A lock is granted only once the previous holder's lock expired, so any
		// two grants are at least LockTTL apart, whatever order the claims ran in.
		for i := range grants {
			for j := i + 1; j < len(grants); j++ {
				d := grants[i].at.Sub(grants[j].at)
				if d < 0 {
					d = -d
				}
				if d < LockTTL {
					rt.Fatalf("holders %d and %d overlap (%s apart): %+v", grants[i].id, grants[j].id, d, grants)
				}
			}
		}
		_ = Release(ctx, s.Writer, grants[len(grants)-1].id)
		if _, err := s.Writer.Exec("UPDATE sync_lock SET run_id = NULL, expires_at = '1970-01-01T00:00:00Z'"); err != nil {
			rt.Fatal(err)
		}
	})
}
