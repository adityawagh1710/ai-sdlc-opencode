package reminders

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var testKeys = Keys{Current: []byte(strings.Repeat("c", 32)), Previous: []byte(strings.Repeat("p", 32))}

func TestUnsubscribeTokenRoundTrip(t *testing.T) {
	tok := UnsubscribeToken(testKeys, 42, now0)
	if id, err := VerifyUnsubscribe(testKeys, tok); err != nil || id != 42 {
		t.Fatalf("%d %v", id, err)
	}
	// Issued before a rotation: still valid with the old secret as Previous.
	old := UnsubscribeToken(Keys{Current: testKeys.Previous}, 7, now0)
	if id, err := VerifyUnsubscribe(testKeys, old); err != nil || id != 7 {
		t.Fatalf("rotated: %d %v", id, err)
	}
	for _, bad := range []string{"", "!!!", base64.RawURLEncoding.EncodeToString([]byte("short")),
		UnsubscribeToken(Keys{Current: []byte(strings.Repeat("x", 32))}, 42, now0),
		UnsubscribeToken(testKeys, 0, now0)} {
		if _, err := VerifyUnsubscribe(testKeys, bad); !errors.Is(err, ErrInvalidToken) {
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
		raw, _ := base64.RawURLEncoding.DecodeString(UnsubscribeToken(testKeys, userID, now0))
		i := rapid.IntRange(0, len(raw)-1).Draw(t, "index")
		delta := byte(rapid.IntRange(1, 255).Draw(t, "delta"))
		raw[i] ^= delta
		if _, err := VerifyUnsubscribe(testKeys, base64.RawURLEncoding.EncodeToString(raw)); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("byte %d ^ %d still verifies", i, delta)
		}
	})
}
