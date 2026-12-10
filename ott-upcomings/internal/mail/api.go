package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"ott-tracker/internal/outbound"
)

// ProviderHost is the only host the API sender may reach (Resend's HTTPS email API).
const ProviderHost = "api.resend.com"

const providerURL = "https://" + ProviderHost + "/emails"

// APISender sends through the provider's HTTPS API when EMAIL_API_KEY is set.
// Requests go through internal/outbound, restricted to ProviderHost.
type APISender struct {
	Key    string
	From   string
	client *outbound.Client
	url    string
}

// NewAPISender returns a sender for the real provider.
func NewAPISender(key, from string) APISender {
	return APISender{Key: key, From: from, client: outbound.New(ProviderHost), url: providerURL}
}

// Send posts m; errors carry the HTTP status only, never the key or the recipient.
func (s APISender) Send(ctx context.Context, m Message) error {
	body := map[string]any{
		"from": s.From, "to": []string{m.To}, "subject": m.Subject, "text": m.Text, "html": m.HTML,
	}
	if len(m.Headers) > 0 {
		if err := checkHeaders(m.Headers); err != nil {
			return err
		}
		body["headers"] = m.Headers
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(payload))
	if err != nil {
		return errors.New("mail: api: bad request")
	}
	req.Header.Set("Authorization", "Bearer "+s.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("mail: api: %w", err)
	}
	if res.Status < 200 || res.Status > 299 {
		return fmt.Errorf("mail: api: status %d", res.Status)
	}
	return nil
}

// NewSender picks the API sender when a key is set, otherwise SMTP.
func NewSender(smtpURL, apiKey, from string) Sender {
	if apiKey != "" {
		return NewAPISender(apiKey, from)
	}
	return SMTPSender{URL: smtpURL, From: from}
}
