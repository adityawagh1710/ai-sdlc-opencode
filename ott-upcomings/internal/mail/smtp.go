package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	"time"
)

const smtpTimeout = 20 * time.Second

// SMTPSender sends over SMTP, e.g. smtp://localhost:1025 (Mailpit) or smtps://user:pass@host:465.
// Credentials are only sent over TLS (net/smtp's PlainAuth refuses otherwise, except on loopback).
type SMTPSender struct {
	URL  string
	From string
}

// Send delivers m; errors name neither the recipient nor credentials.
func (s SMTPSender) Send(ctx context.Context, m Message) error {
	u, err := url.Parse(s.URL)
	if err != nil || (u.Scheme != "smtp" && u.Scheme != "smtps") || u.Hostname() == "" {
		return errors.New("mail: bad SMTP_URL")
	}
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return errors.New("mail: bad EMAIL_FROM")
	}
	if strings.ContainsAny(m.To, "\r\n") {
		return ErrBadAddress
	}
	body, err := buildMIME(from, m, time.Now())
	if err != nil {
		return err
	}
	c, err := dialSMTP(ctx, u)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	return deliver(c, u, from.Address, m.To, body)
}

func dialSMTP(ctx context.Context, u *url.URL) (*smtp.Client, error) {
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = map[string]string{"smtp": "25", "smtps": "465"}[u.Scheme]
	}
	d := net.Dialer{Timeout: smtpTimeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, errors.New("mail: smtp: connect failed")
	}
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))
	if u.Scheme == "smtps" {
		conn = tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return nil, errors.New("mail: smtp: handshake failed")
	}
	return c, nil
}

// deliver runs the SMTP dialogue. Off loopback, smtp:// must upgrade with
// STARTTLS unless the URL sets starttls=optional (a relay on a private
// network, such as the bundled Mailpit). Errors carry the failing step and
// reply code only, never the server's text, which can echo the recipient.
func deliver(c *smtp.Client, u *url.URL, from, to string, body []byte) error {
	host := u.Hostname()
	if u.Scheme == "smtp" && !isLoopback(host) {
		offered, _ := c.Extension("STARTTLS")
		if !offered && u.Query().Get("starttls") != "optional" {
			return errors.New("mail: smtp: server does not offer STARTTLS")
		}
		if offered {
			if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return errors.New("mail: smtp: STARTTLS failed")
			}
		}
	}
	if u.User != nil {
		pass, _ := u.User.Password()
		if err := c.Auth(smtp.PlainAuth("", u.User.Username(), pass, host)); err != nil {
			return stepError("AUTH", err)
		}
	}
	if err := c.Mail(from); err != nil {
		return stepError("MAIL", err)
	}
	if err := c.Rcpt(to); err != nil {
		return stepError("RCPT", err)
	}
	w, err := c.Data()
	if err != nil {
		return stepError("DATA", err)
	}
	if _, err := w.Write(body); err != nil {
		return stepError("DATA", err)
	}
	if err := w.Close(); err != nil {
		return stepError("DATA", err)
	}
	_ = c.Quit() // the message is accepted; a failed QUIT changes nothing
	return nil
}

func stepError(step string, err error) error {
	var pe *textproto.Error
	if errors.As(err, &pe) {
		return fmt.Errorf("mail: smtp: %s rejected (%d)", step, pe.Code)
	}
	return fmt.Errorf("mail: smtp: %s failed", step)
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// buildMIME renders a multipart/alternative message with text and HTML parts.
func buildMIME(from *mail.Address, m Message, now time.Time) ([]byte, error) {
	if err := checkHeaders(m.Headers); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	id := make([]byte, 12)
	_, _ = rand.Read(id)
	domain := from.Address[strings.LastIndexByte(from.Address, '@')+1:]
	headers := [][2]string{
		{"From", from.String()},
		{"To", m.To},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", now.UTC().Format(time.RFC1123Z)},
		{"Message-ID", "<" + hex.EncodeToString(id) + "@" + domain + ">"},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative; boundary=" + mw.Boundary()},
	}
	for _, k := range slices.Sorted(maps.Keys(m.Headers)) {
		headers = append(headers, [2]string{k, m.Headers[k]})
	}
	var head bytes.Buffer
	for _, h := range headers {
		head.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	head.WriteString("\r\n")
	for _, part := range [][2]string{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		pw, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part[0] + "; charset=utf-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		qw := quotedprintable.NewWriter(pw)
		if _, err := qw.Write([]byte(part[1])); err != nil {
			return nil, err
		}
		if err := qw.Close(); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return append(head.Bytes(), b.Bytes()...), nil
}
