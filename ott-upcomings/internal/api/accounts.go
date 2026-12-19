package api

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"ott-tracker/internal/auth"
	"ott-tracker/internal/config"
	"ott-tracker/internal/db"
	"ott-tracker/internal/httpx"
	"ott-tracker/internal/mail"
)

// Account endpoint error codes (specs/passwordless-auth, specs/user-sessions).
const (
	CodeInvalidEmail       = "invalid_email"
	CodeInvalidDisplayName = "invalid_display_name"
	CodeConsentRequired    = "consent_required"
	CodeInvalidCode        = "invalid_code"
	CodeUnauthenticated    = "unauthenticated"
	CodeInvalidBody        = "invalid_body"
)

// authLimiter is the cheap per-IP first filter in front of the DB-backed limits (design 5).
var authLimiter = httpx.NewLimiter(30, 30)

// The Service owns the email worker, so one is kept per database and config.
type svcKey struct {
	db             *sql.DB
	secretHash     [32]byte
	prevSecretHash [32]byte
	smtpURLHash    [32]byte
	emailKeyHash   [32]byte
	emailFrom      string
}

var (
	svcMu      sync.Mutex
	svcCache   *auth.Service
	svcCacheID svcKey
)

func authServiceKey(store *db.Store, c config.Auth) svcKey {
	return svcKey{
		db:             store.Writer,
		secretHash:     sha256.Sum256(c.Secret),
		prevSecretHash: sha256.Sum256(c.PreviousSecret),
		smtpURLHash:    sha256.Sum256([]byte(c.SMTPURL)),
		emailKeyHash:   sha256.Sum256([]byte(c.EmailAPIKey)),
		emailFrom:      c.EmailFrom,
	}
}

func authService(store *db.Store, c config.Auth) *auth.Service {
	key := authServiceKey(store, c)
	svcMu.Lock()
	var old *auth.Service
	if svcCache == nil || svcCacheID != key {
		old = svcCache
		svcCache = &auth.Service{
			DB:     store.Writer,
			Keys:   auth.Keys{Current: c.Secret, Previous: c.PreviousSecret},
			Sender: newSender(c),
			Now:    func() time.Time { return now() },
		}
		svcCacheID = key
	}
	svc := svcCache
	svcMu.Unlock()
	if old != nil {
		old.Close()
	}
	return svc
}

// newSender is a seam so tests can capture emails.
var newSender = func(c config.Auth) mail.Sender { return mail.NewSender(c.SMTPURL, c.EmailAPIKey, c.EmailFrom) }

// accountRequest runs the shared checks for every account endpoint: auth
// configured, size limits, the per-IP filter and the CSRF rules. It returns
// the config and store, or false after writing the response.
func accountRequest(w http.ResponseWriter, r *http.Request) (config.Auth, *db.Store, bool) {
	c, ok := authConfig(w)
	// guard skips the per-IP filter for the server's own /account renders, as for
	// catalog reads; the session cookie still decides who the user is.
	if !ok || !guard(w, r, authLimiter) || !auth.CheckMutation(w, r, c.AppOrigin) {
		return config.Auth{}, nil, false
	}
	auth.Private(w)
	store, err := storeFn()
	if err != nil {
		httpx.Internal(w, r, err)
		return config.Auth{}, nil, false
	}
	return c, store, true
}

// decodeBody decodes the JSON body into v: 413 when too large, invalid_param
// naming the field when a field has the wrong type, invalid_body otherwise
// (including a body that is not an object at all).
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	var typeErr *json.UnmarshalTypeError
	if err := dec.Decode(v); httpx.TooLarge(err) {
		httpx.RejectTooLarge(w)
		return false
	} else if errors.As(err, &typeErr) && typeErr.Field != "" {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeInvalidParam, fmt.Sprintf("%q has the wrong type.", typeErr.Field))
		return false
	} else if err != nil {
		httpx.Error(w, http.StatusBadRequest, CodeInvalidBody, "The request body is not valid JSON.")
		return false
	}
	return true
}

var codeSent = map[string]string{"status": "code_sent"}

// writeCodeOutcome maps a sign-up or request-code result to its response.
func writeCodeOutcome(w http.ResponseWriter, r *http.Request, out auth.Outcome, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidEmail):
		httpx.Error(w, http.StatusBadRequest, CodeInvalidEmail, "Enter a valid email address.")
	case errors.Is(err, auth.ErrInvalidDisplayName):
		httpx.Error(w, http.StatusBadRequest, CodeInvalidDisplayName, "Display names are up to 40 characters, without links or < >.")
	case errors.Is(err, auth.ErrConsentRequired):
		httpx.Error(w, http.StatusBadRequest, CodeConsentRequired, "Please accept the privacy notice to create an account.")
	case err != nil:
		httpx.Internal(w, r, err)
	case out.RetryAfter > 0:
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(out.RetryAfter.Seconds()))))
		httpx.Error(w, http.StatusTooManyRequests, httpx.CodeRateLimited, "Too many code requests. Please wait and try again.")
	default:
		httpx.JSON(w, http.StatusAccepted, codeSent)
	}
}

// Signup handles POST /api/auth/signup; in test mode its rate limits follow the test clock header.
func Signup(w http.ResponseWriter, r *http.Request) {
	c, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Email         string `json:"email"`
		DisplayName   string `json:"display_name"`
		Consent       bool   `json:"consent"`
		NoticeVersion string `json:"notice_version"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	ctx = auth.WithLimitClock(ctx, testClock(r, authClockRange))
	out, err := authService(store, c).Signup(ctx, auth.SignupInput{
		Email: body.Email, DisplayName: body.DisplayName, Consent: body.Consent,
		NoticeVersion: body.NoticeVersion, IP: httpx.ClientIP(r, trusted()),
	})
	writeCodeOutcome(w, r, out, err)
}

// RequestCode handles POST /api/auth/request-code; in test mode its rate limits follow the test clock header.
func RequestCode(w http.ResponseWriter, r *http.Request) {
	c, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	ctx = auth.WithLimitClock(ctx, testClock(r, authClockRange))
	out, err := authService(store, c).RequestCode(ctx, body.Email, httpx.ClientIP(r, trusted()))
	writeCodeOutcome(w, r, out, err)
}

// VerifyCode handles POST /api/auth/verify-code.
func VerifyCode(w http.ResponseWriter, r *http.Request) {
	c, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	in, ok, err := authService(store, c).VerifyAndSignIn(ctx, body.Email, body.Code, auth.SessionToken(r), r.UserAgent())
	switch {
	case errors.Is(err, auth.ErrInvalidEmail):
		httpx.Error(w, http.StatusBadRequest, CodeInvalidEmail, "Enter a valid email address.")
	case err != nil:
		httpx.Internal(w, r, err)
	case !ok:
		httpx.Error(w, http.StatusBadRequest, CodeInvalidCode, "That code didn't work. Check it or request a new one.")
	default:
		auth.SetSessionCookie(w, in.Token)
		httpx.JSON(w, http.StatusOK, map[string]auth.Profile{"user": in.Profile})
	}
}

// currentSession resolves the request's session, or writes 401.
func currentSession(w http.ResponseWriter, r *http.Request, store *db.Store) (auth.Session, bool) {
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	s, ok, err := auth.LookupSession(ctx, store.Reader, store.Writer, auth.SessionToken(r), now())
	if err != nil {
		httpx.Internal(w, r, err)
		return auth.Session{}, false
	}
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, CodeUnauthenticated, "Please sign in.")
		return auth.Session{}, false
	}
	return s, true
}

// Logout handles POST /api/auth/logout: ends this session, if any, and clears the cookie.
func Logout(w http.ResponseWriter, r *http.Request) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if err := auth.EndSession(ctx, store.Writer, auth.SessionToken(r)); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	auth.ClearSessionCookie(w)
	noContent(w)
}

// LogoutAll handles POST /api/auth/logout-all: ends every session of the user.
func LogoutAll(w http.ResponseWriter, r *http.Request) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	if err := auth.RevokeAllSessions(ctx, store.Writer, s.UserID); err != nil {
		httpx.Internal(w, r, err)
		return
	}
	auth.ClearSessionCookie(w)
	noContent(w)
}

// ListSessions handles GET /api/sessions.
func ListSessions(w http.ResponseWriter, r *http.Request) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	list, err := auth.ListSessions(ctx, store.Reader, s.UserID, s.ID, now())
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string][]auth.SessionInfo{"sessions": list})
}

// RevokeSession handles DELETE /api/sessions/{id}; another user's id is 404.
func RevokeSession(w http.ResponseWriter, r *http.Request, rawID string) {
	_, store, ok := accountRequest(w, r)
	if !ok {
		return
	}
	s, ok := currentSession(w, r, store)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such session.")
		return
	}
	ctx, cancel := httpx.DBContext(r)
	defer cancel()
	revoked, err := auth.RevokeSession(ctx, store.Writer, s.UserID, id)
	switch {
	case err != nil:
		httpx.Internal(w, r, err)
	case !revoked:
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such session.")
	default:
		if id == s.ID {
			auth.ClearSessionCookie(w)
		}
		noContent(w)
	}
}

func noContent(w http.ResponseWriter) {
	httpx.SetCommonHeaders(w)
	w.WriteHeader(http.StatusNoContent)
}
