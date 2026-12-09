package mail

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/outbound"
)

var unsub = map[string]string{
	"List-Unsubscribe":      "<http://localhost:3000/api/reminders/unsubscribe?t=abc>",
	"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
}

// Extra headers survive the outbox and reach both senders.
func TestExtraHeadersRoundTrip(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 10, 3, 30, 0, 0, time.UTC)
	m := Message{To: "asha@example.com", Subject: "Reminder", Text: "t", HTML: "<p>h</p>", Headers: unsub}
	if err := Enqueue(ctx, s.Writer, m, "reminder", 0, now); err != nil {
		t.Fatal(err)
	}
	f := &fakeSender{}
	if res, err := Deliver(ctx, s.Writer, f, now, 10); err != nil || res.Sent != 1 {
		t.Fatalf("deliver: %+v %v", res, err)
	}
	if got := f.sent[0].Headers; got["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" || got["List-Unsubscribe"] != unsub["List-Unsubscribe"] {
		t.Fatalf("headers %v", got)
	}

	addr, raw := fakeSMTP(t, false)
	if err := (SMTPSender{URL: "smtp://" + addr, From: "OTT Tracker <no-reply@localhost>"}).Send(ctx, f.sent[0]); err != nil {
		t.Fatal(err)
	}
	msg := <-raw
	for _, want := range []string{"List-Unsubscribe: <http://localhost:3000/api/reminders/unsubscribe?t=abc>", "List-Unsubscribe-Post: List-Unsubscribe=One-Click"} {
		if !strings.Contains(msg, want) {
			t.Errorf("SMTP message misses %q", want)
		}
	}

	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}))
	t.Cleanup(srv.Close)
	base, client, ok := outbound.TestOverride(srv.URL, "test")
	if !ok {
		t.Fatal("test override refused")
	}
	if err := (APISender{Key: "k", From: "a@example.com", client: client, url: base + "/emails"}).Send(ctx, f.sent[0]); err != nil {
		t.Fatal(err)
	}
	if h, _ := body["headers"].(map[string]any); h["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Fatalf("API body headers %v", body["headers"])
	}
}

func TestHeadersCannotInject(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	for _, h := range []map[string]string{{"X-A": "v\r\nBcc: x@example.com"}, {"X-A\nB": "v"}, {"": "v"}, {"X A": "v"}} {
		m := Message{To: "asha@example.com", Subject: "s", Text: "t", HTML: "h", Headers: h}
		if err := Enqueue(ctx, s.Writer, m, "reminder", 0, time.Now()); !errors.Is(err, ErrBadHeader) {
			t.Errorf("%q: enqueue %v", h, err)
		}
		if _, err := buildMIME(nil, m, time.Now()); err == nil {
			t.Errorf("%q: buildMIME accepted", h)
		}
		if err := (APISender{}).Send(ctx, m); !errors.Is(err, ErrBadHeader) {
			t.Errorf("%q: api %v", h, err)
		}
	}
}
