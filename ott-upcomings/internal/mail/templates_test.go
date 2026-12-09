package mail

import (
	"regexp"
	"strings"
	"testing"
)

func TestLoginCodeEscapesTheDisplayNameInHTML(t *testing.T) {
	m, err := LoginCode("asha@example.com", "<b>x</b>", "482913")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.HTML, "<b>x</b>") || !strings.Contains(m.HTML, "&lt;b&gt;x&lt;/b&gt;") {
		t.Errorf("display name not escaped in HTML:\n%s", m.HTML)
	}
}

func TestLoginCodeContent(t *testing.T) {
	m, err := LoginCode("asha@example.com", "", "004213")
	if err != nil {
		t.Fatal(err)
	}
	if m.To != "asha@example.com" || m.Subject != LoginCodeSubject {
		t.Errorf("envelope: %+v", m)
	}
	if strings.Contains(m.Subject, "004213") {
		t.Error("the code must not be in the subject")
	}
	for name, body := range map[string]string{"text": m.Text, "html": m.HTML} {
		if !strings.Contains(body, "004213") || !strings.Contains(body, "10 minutes") || !strings.Contains(body, "ignore") {
			t.Errorf("%s part misses code, validity or ignore note:\n%s", name, body)
		}
		if regexp.MustCompile(`(?i)https?://`).MatchString(body) {
			t.Errorf("%s part contains a link", name)
		}
	}
}

func TestLoginCodeRejectsHeaderInjection(t *testing.T) {
	if _, err := LoginCode("a@example.com\r\nBcc: x@evil.test", "", "123456"); err == nil {
		t.Fatal("recipient with CRLF accepted")
	}
}
