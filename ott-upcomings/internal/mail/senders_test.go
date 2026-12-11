package mail

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/outbound"
)

// fakeSMTP accepts one message, or rejects RCPT when rejectRcpt is set.
func fakeSMTP(t *testing.T, rejectRcpt bool) (addr string, got <-chan string) {
	return fakeSMTPWith(t, rejectRcpt, nil)
}

// fakeSMTPWith also advertises AUTH PLAIN and records the AUTH line in auth.
func fakeSMTPWith(t *testing.T, rejectRcpt bool, auth chan<- string) (addr string, got <-chan string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	out := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r := bufio.NewReader(conn)
		say := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
		say("220 fake ESMTP")
		var data strings.Builder
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO") && auth != nil:
				say("250-fake")
				say("250 AUTH PLAIN")
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				say("250 fake")
			case strings.HasPrefix(cmd, "AUTH"):
				auth <- strings.TrimSpace(line)
				say("235 ok")
			case strings.HasPrefix(cmd, "RCPT") && rejectRcpt:
				say("550 no such user asha@example.com")
			case cmd == "DATA":
				say("354 go ahead")
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					data.WriteString(l)
				}
				say("250 queued")
				out <- data.String()
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	return ln.Addr().String(), out
}

func TestSMTPSenderDeliversAMultipartMessage(t *testing.T) {
	addr, got := fakeSMTP(t, false)
	m, _ := LoginCode("asha@example.com", "Asha", "482913")
	s := SMTPSender{URL: "smtp://" + addr, From: "OTT Tracker <no-reply@localhost>"}
	if err := s.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	msg := <-got
	for _, want := range []string{"To: asha@example.com", "Subject: " + LoginCodeSubject, "multipart/alternative",
		"text/plain; charset=utf-8", "text/html; charset=utf-8", "482913"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message misses %q", want)
		}
	}
}

func TestSMTPSenderErrorsHideTheServerReply(t *testing.T) {
	addr, _ := fakeSMTP(t, true)
	m, _ := LoginCode("asha@example.com", "", "482913")
	err := SMTPSender{URL: "smtp://" + addr, From: "a@localhost"}.Send(context.Background(), m)
	if err == nil || !strings.Contains(err.Error(), "RCPT rejected (550)") || strings.Contains(err.Error(), "asha") {
		t.Fatalf("err = %v", err)
	}
}

func TestSMTPSenderRejectsBadConfigAndAddresses(t *testing.T) {
	m, _ := LoginCode("asha@example.com", "", "482913")
	for name, s := range map[string]SMTPSender{
		"scheme":      {URL: "http://localhost:1025", From: "a@localhost"},
		"from":        {URL: "smtp://localhost:1025", From: "nope"},
		"unreachable": {URL: "smtp://127.0.0.1:1", From: "a@localhost"},
	} {
		if err := s.Send(context.Background(), m); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	bad := Message{To: "a@example.com\r\nBcc: x@evil.test"}
	if err := (SMTPSender{URL: "smtp://localhost:1025", From: "a@localhost"}).Send(context.Background(), bad); !errors.Is(err, ErrBadAddress) {
		t.Errorf("CRLF recipient: %v", err)
	}
}

func TestAPISenderPostsJSONWithTheKey(t *testing.T) {
	var body map[string]any
	var auth string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	base, client, ok := outbound.TestOverride(srv.URL, "test")
	if !ok {
		t.Fatal("test override refused")
	}
	s := APISender{Key: "re_test_key", From: "a@example.com", client: client, url: base + "/emails"}
	m, _ := LoginCode("asha@example.com", "", "482913")
	if err := s.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer re_test_key" || body["subject"] != LoginCodeSubject || body["to"].([]any)[0] != "asha@example.com" {
		t.Errorf("auth=%q body=%v", auth, body)
	}
	status = http.StatusUnprocessableEntity
	if err := s.Send(context.Background(), m); err == nil || strings.Contains(err.Error(), "re_test_key") {
		t.Errorf("error status: %v", err)
	}
}

func TestAPISenderOnlyReachesTheProvider(t *testing.T) {
	s := NewAPISender("k", "a@example.com")
	s.url = "https://evil.example.com/emails"
	m, _ := LoginCode("asha@example.com", "", "482913")
	if err := s.Send(context.Background(), m); !errors.Is(err, outbound.ErrHostNotAllowed) {
		t.Fatalf("err = %v", err)
	}
}

func TestNewSenderPrefersTheAPIKey(t *testing.T) {
	if _, ok := NewSender("smtp://localhost:1025", "", "a@localhost").(SMTPSender); !ok {
		t.Error("no key should give SMTP")
	}
	if _, ok := NewSender("smtp://localhost:1025", "key", "a@localhost").(APISender); !ok {
		t.Error("a key should give the API sender")
	}
}

func TestSMTPSenderAuthenticatesWhenTheURLHasCredentials(t *testing.T) {
	auth := make(chan string, 1)
	addr, got := fakeSMTPWith(t, false, auth)
	m, _ := LoginCode("asha@example.com", "", "482913")
	s := SMTPSender{URL: "smtp://user:pass@" + addr, From: "a@localhost"}
	if err := s.Send(context.Background(), m); err != nil {
		t.Fatal(err)
	}
	<-got
	if line := <-auth; !strings.HasPrefix(line, "AUTH PLAIN") {
		t.Errorf("auth line %q", line)
	}
}

func TestSMTPSenderNeedsTLSForSMTPS(t *testing.T) {
	addr, _ := fakeSMTP(t, false)
	m, _ := LoginCode("asha@example.com", "", "482913")
	// The fake speaks plain SMTP, so the TLS handshake must fail rather than fall back.
	if err := (SMTPSender{URL: "smtps://" + addr, From: "a@localhost"}).Send(context.Background(), m); err == nil {
		t.Fatal("smtps fell back to plain text")
	}
}

func TestIsLoopback(t *testing.T) {
	for host, want := range map[string]bool{"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "::1": true,
		"mail.example.com": false, "10.0.0.1": false} {
		if isLoopback(host) != want {
			t.Errorf("isLoopback(%q) != %v", host, want)
		}
	}
}

// A non-loopback smtp:// server that offers no STARTTLS is refused before MAIL, unless the URL sets starttls=optional.
func TestSMTPNeedsSTARTTLSOffLoopback(t *testing.T) {
	for raw, wantSent := range map[string]bool{
		"smtp://mail.example.com:25":                   false,
		"smtp://mailpit:1025?starttls=optional":        true,
		"smtp://mail.example.com:25?starttls=optional": true,
		"smtp://mail.example.com:25?starttls=required": false,
	} {
		t.Run(raw, func(t *testing.T) {
			addr, got := fakeSMTP(t, false)
			loop, _ := url.Parse("smtp://" + addr)
			c, err := dialSMTP(context.Background(), loop)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c.Close() }()
			u, _ := url.Parse(raw)
			err = deliver(c, u, "a@localhost", "asha@example.com", []byte("Subject: x\r\n\r\nbody\r\n"))
			if !wantSent {
				if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
					t.Fatalf("plain-text send to a non-loopback server: err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-got:
			case <-time.After(2 * time.Second):
				t.Fatal("message never reached the server")
			}
		})
	}
}
