package reminders

import (
	"bytes"
	"embed"
	htmltemplate "html/template"
	"net/url"
	"sort"
	"strconv"
	"strings"
	texttemplate "text/template"
	"time"
	"unicode"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/mail"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

var (
	digestText = texttemplate.Must(texttemplate.ParseFS(templateFS, "templates/digest.txt.tmpl"))
	digestHTML = htmltemplate.Must(htmltemplate.ParseFS(templateFS, "templates/digest.html.tmpl"))
)

var platformLabels = map[string]string{
	"netflix": "Netflix", "prime-video": "Prime Video", "jiohotstar": "JioHotstar", "sonyliv": "SonyLIV",
	"zee5": "Zee5", "aha": "aha", "sunnxt": "Sun NXT", "apple-tv": "Apple TV", "mx-player": "MX Player", "hoichoi": "hoichoi",
}

// PlatformLabel returns the display name of a platform slug, or the slug itself.
func PlatformLabel(slug string) string {
	if l, ok := platformLabels[slug]; ok {
		return l
	}
	return slug
}

// DueItem is one title in a digest, built from a due reminder.
type DueItem struct {
	TitleID  int64
	Name     string
	Season   *int64
	Platform string
	TargetAt time.Time
	Note     string
	OldAt    *time.Time
}

type digestItem struct {
	Title, Platform, Date, When, Note, URL string
	at                                     time.Time
}

type digestData struct {
	Name                       string
	Items                      []digestItem
	UnsubscribeURL, AccountURL string
}

// cleanText drops control characters, so catalog text can't break headers or layout.
func cleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
}

func dayLabel(t time.Time) string { return t.In(ist.Location).Format("2 Jan 2006") }

func shortDay(t time.Time) string { return t.In(ist.Location).Format("2 Jan") }

// whenLabel says how far the release is from now, in IST days.
func whenLabel(target, now time.Time) string {
	switch n := ist.Today(now).DaysUntil(ist.DateOf(target)); {
	case n <= 0:
		return "out today"
	case n == 1:
		return "tomorrow"
	default:
		return "in " + strconv.Itoa(n) + " days"
	}
}

func noteLabel(it DueItem) string {
	switch {
	case it.Note == NoteDateChanged && it.OldAt != nil:
		return "Date changed: " + shortDay(*it.OldAt) + " -> " + shortDay(it.TargetAt)
	case it.Note == NoteDateAnnounced:
		return "Date announced: " + dayLabel(it.TargetAt)
	}
	return ""
}

func titleLabel(it DueItem) string {
	name := cleanText(it.Name)
	if it.Season != nil {
		name += " (Season " + strconv.FormatInt(*it.Season, 10) + ")"
	}
	return name
}

// Digest renders one reminder email for all of a user's due titles, sorted by
// date, with the unsubscribe link in the body and the one-click headers.
func Digest(to, displayName string, items []DueItem, origin, token string, now time.Time) (mail.Message, error) {
	if strings.ContainsAny(to, "\r\n") {
		return mail.Message{}, mail.ErrBadAddress
	}
	unsub := origin + "/unsubscribe?t=" + url.QueryEscape(token)
	data := digestData{Name: cleanText(displayName), UnsubscribeURL: unsub, AccountURL: origin + "/account"}
	for _, it := range items {
		data.Items = append(data.Items, digestItem{
			Title: titleLabel(it), Platform: PlatformLabel(it.Platform), Date: dayLabel(it.TargetAt),
			When: whenLabel(it.TargetAt, now), Note: noteLabel(it),
			URL: origin + "/title/" + strconv.FormatInt(it.TitleID, 10), at: it.TargetAt,
		})
	}
	sort.SliceStable(data.Items, func(i, j int) bool { return data.Items[i].at.Before(data.Items[j].at) })
	var text, html bytes.Buffer
	if err := digestText.Execute(&text, data); err != nil {
		return mail.Message{}, err
	}
	if err := digestHTML.Execute(&html, data); err != nil {
		return mail.Message{}, err
	}
	return mail.Message{
		To: to, Subject: digestSubject(data.Items), Text: text.String(), HTML: html.String(),
		Headers: map[string]string{
			"List-Unsubscribe":      "<" + origin + "/api/reminders/unsubscribe?t=" + url.QueryEscape(token) + ">",
			"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
		},
	}, nil
}

func digestSubject(items []digestItem) string {
	if len(items) == 1 {
		return "Reminder: " + items[0].Title + " on " + items[0].Platform + ", " + items[0].When
	}
	return "Reminder: " + strconv.Itoa(len(items)) + " titles you follow are coming up"
}
