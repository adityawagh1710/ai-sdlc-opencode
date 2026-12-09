package auth

import "strings"

// MaskEmail keeps an address's first character and domain for logs:
// "asha@example.com" becomes "a***@example.com". Logs never hold a full address.
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" {
		return "***"
	}
	return local[:1] + "***@" + domain
}
