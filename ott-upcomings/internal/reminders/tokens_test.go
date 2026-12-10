package reminders

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const createdA = "2026-12-01T00:00:00Z"

// createdAtOf looks up created_at in a fixed map, like the users table.
func createdAtOf(m map[int64]string) func(int64) (string, error) {
	return func(id int64) (string, error) {
		c, ok := m[id]
		if !ok {
			return "", sql.ErrNoRows
		}
		return c, nil
	}
}

var accounts = createdAtOf(map[int64]string{42: createdA, 7: createdA, 1: createdA})

// anyAccount says every id exists with created_at createdA, so only the MAC decides.
func anyAccount(int64) (string, error) { return createdA, nil }

var testKeys = Keys{Current: []byte(strings.Repeat("c", 32)), Previous: []byte(strings.Repeat("p", 32))}

func TestUnsubscribeTokenRoundTrip(t *testing.T) {
	tok := UnsubscribeToken(testKeys, 42, createdA, now0)
	if id, err := VerifyUnsubscribe(testKeys, tok, accounts); err != nil || id != 42 {
		t.Fatalf("%d %v", id, err)
	}
	// Issued before a rotation: still valid with the old secret as Previous.
	old := UnsubscribeToken(Keys{Current: testKeys.Previous}, 7, createdA, now0)
	if id, err := VerifyUnsubscribe(testKeys, old, accounts); err != nil || id != 7 {
		t.Fatalf("rotated: %d %v", id, err)
	}
	for _, bad := range []string{"", "!!!", base64.RawURLEncoding.EncodeToString([]byte("short")),
		UnsubscribeToken(Keys{Current: []byte(strings.Repeat("x", 32))}, 42, createdA, now0),
		UnsubscribeToken(testKeys, 0, createdA, now0)} {
		if _, err := VerifyUnsubscribe(testKeys, bad, accounts); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if strings.Contains(tok, "@") {
		t.Error("token looks like it holds an address")
	}
}

// Any single-byte change to a valid token makes it invalid.
func TestTamperedTokensNeverVerify(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		userID := rapid.Int64Range(1, 1<<40).Draw(t, "user")
		raw, _ := base64.RawURLEncoding.DecodeString(UnsubscribeToken(testKeys, userID, createdA, now0))
		i := rapid.IntRange(0, len(raw)-1).Draw(t, "index")
		delta := byte(rapid.IntRange(1, 255).Draw(t, "delta"))
		raw[i] ^= delta
		if _, err := VerifyUnsubscribe(testKeys, base64.RawURLEncoding.EncodeToString(raw), anyAccount); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("byte %d ^ %d still verifies", i, delta)
		}
	})
}

// A link stays tied to the account it was sent to: after that account is
// deleted and a new one reuses its id, the old link is invalid.
func TestTokenDoesNotOutliveItsAccount(t *testing.T) {
	tok := UnsubscribeToken(testKeys, 1, createdA, now0)
	reused := createdAtOf(map[int64]string{1: "2026-12-20T00:00:00Z"})
	if _, err := VerifyUnsubscribe(testKeys, tok, reused); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token for a deleted account verified for the new one: %v", err)
	}
	if _, err := VerifyUnsubscribe(testKeys, tok, createdAtOf(nil)); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token for a missing account: %v", err)
	}
	boom := errors.New("db down")
	if _, err := VerifyUnsubscribe(testKeys, tok, func(int64) (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Fatalf("lookup errors must surface: %v", err)
	}
}
