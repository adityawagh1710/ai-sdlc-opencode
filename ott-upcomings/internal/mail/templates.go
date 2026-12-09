// Package mail renders emails, queues them in the email_outbox table and
// sends them over SMTP (Mailpit by default) or a provider's HTTPS API.
package mail

import (
	"bytes"
	"embed"
	"errors"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
)

// LoginCodeSubject is fixed and never contains the code, so lock-screen previews don't show it.
const LoginCodeSubject = "Your OTT Tracker sign-in code"

// KindLoginCode is the email_outbox.kind of code emails.
const KindLoginCode = "login_code"

// ErrBadAddress is returned for an address that could inject headers.
var ErrBadAddress = errors.New("mail: bad address")

// Message is one rendered email.
type Message struct {
	To      string
	Subject string
	Text    string
	HTML    string
	// Headers are extra headers such as List-Unsubscribe; names and values must not hold CR or LF.
	Headers map[string]string
}

//go:embed templates/*.tmpl
var templateFS embed.FS

var (
	loginText = texttemplate.Must(texttemplate.ParseFS(templateFS, "templates/login_code.txt.tmpl"))
	loginHTML = htmltemplate.Must(htmltemplate.ParseFS(templateFS, "templates/login_code.html.tmpl"))
)

// LoginCode renders a code email; html/template escapes the display name.
func LoginCode(to, displayName, code string) (Message, error) {
	if strings.ContainsAny(to, "\r\n") {
		return Message{}, ErrBadAddress
	}
	data := struct{ Name, Code string }{displayName, code}
	var text, html bytes.Buffer
	if err := loginText.Execute(&text, data); err != nil {
		return Message{}, err
	}
	if err := loginHTML.Execute(&html, data); err != nil {
		return Message{}, err
	}
	return Message{To: to, Subject: LoginCodeSubject, Text: text.String(), HTML: html.String()}, nil
}
