package db

import (
	"testing"
	"time"
)

func TestSyncStatusUses36Hours(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	for _, tc := range []struct {
		last *time.Time
		want string
	}{
		{nil, "stale"},
		{at(time.Hour), "ok"},
		{at(StaleAfter), "ok"},
		{at(StaleAfter + time.Second), "stale"},
		{at(48 * time.Hour), "stale"},
	} {
		if got := SyncStatus(tc.last, now); got != tc.want {
			t.Errorf("SyncStatus(%v) = %s, want %s", tc.last, got, tc.want)
		}
	}
}
