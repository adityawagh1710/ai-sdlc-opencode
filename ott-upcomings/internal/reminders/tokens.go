package reminders

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
	"strconv"
	"time"
)

// ErrInvalidToken means an unsubscribe token is malformed or its MAC doesn't match.
var ErrInvalidToken = errors.New("reminders: invalid unsubscribe token")

const (
	macLen   = 16
	tokenLen = 8 + 4 + macLen
)

// Keys are the current and (during rotation) previous AUTH_SECRET.
type Keys struct {
	Current, Previous []byte
}

// unsubMAC also covers the account's created_at: SQLite can reuse a deleted
// account's id, and a link must never act on a later account with that id.
func unsubMAC(secret []byte, userID int64, createdAt string, day uint32) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("unsub|" + strconv.FormatInt(userID, 10) + "|" + createdAt + "|" + strconv.FormatUint(uint64(day), 10)))
	return m.Sum(nil)[:macLen]
}

// UnsubscribeToken is base64url(user id, issue day, HMAC[:16]) for the account
// created at createdAt. It holds no email and never expires: one-click links
// must keep working.
func UnsubscribeToken(k Keys, userID int64, createdAt string, now time.Time) string {
	var day uint32
	if d := now.Unix() / 86400; d > 0 && d <= math.MaxUint32 {
		day = uint32(d)
	}
	var uid uint64
	if userID > 0 {
		uid = uint64(userID)
	}
	b := make([]byte, 0, tokenLen)
	b = binary.BigEndian.AppendUint64(b, uid)
	b = binary.BigEndian.AppendUint32(b, day)
	b = append(b, unsubMAC(k.Current, userID, createdAt, day)...)
	return base64.RawURLEncoding.EncodeToString(b)
}

// VerifyUnsubscribe returns the token's user id, checking the MAC in constant
// time against the current and then the previous secret. createdAt looks up the
// account's created_at; a missing account (sql.ErrNoRows) is an invalid token.
func VerifyUnsubscribe(k Keys, token string, createdAt func(userID int64) (string, error)) (int64, error) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) != tokenLen {
		return 0, ErrInvalidToken
	}
	uid := binary.BigEndian.Uint64(b[:8])
	day := binary.BigEndian.Uint32(b[8:12])
	if uid == 0 || uid > math.MaxInt64 {
		return 0, ErrInvalidToken
	}
	userID := int64(uid)
	created, err := createdAt(userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrInvalidToken
	}
	if err != nil {
		return 0, err
	}
	for _, secret := range [][]byte{k.Current, k.Previous} {
		if len(secret) > 0 && hmac.Equal(b[12:], unsubMAC(secret, userID, created, day)) {
			return userID, nil
		}
	}
	return 0, ErrInvalidToken
}
