package licence

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteICS writes reminders as an iCalendar file (RFC 5545) of all-day events.
// This is how the tool "sends" staged reminders without any network: the owner
// imports the file into the phone or computer calendar they already use, and
// that calendar does the alerting. Each event's UID is built from the
// licence, the day and the stage, so importing the same reminders again does
// not double them in calendars that honour UIDs.
func WriteICS(w io.Writer, business string, reminders []Reminder, stamp time.Time) error {
	var b strings.Builder
	line := func(s string) { b.WriteString(fold(s)) }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Open MSME//Agri-Input Licence Renewal Tracker//EN")
	line("CALSCALE:GREGORIAN")
	name := "Licence renewals"
	if strings.TrimSpace(business) != "" {
		name += " — " + strings.TrimSpace(business)
	}
	line("X-WR-CALNAME:" + escapeText(name))
	ts := stamp.UTC().Format("20060102T150405Z")
	for _, r := range reminders {
		summary := r.Title
		if r.Premises != "" {
			summary += " (" + r.Premises + ")"
		}
		summary += ": " + r.Stage
		line("BEGIN:VEVENT")
		line(fmt.Sprintf("UID:%s-%s-%s@agri-input-licence-renewal-tracker", r.LicenceID, r.Date.Compact(), uidStage(r.Stage)))
		line("DTSTAMP:" + ts)
		line("DTSTART;VALUE=DATE:" + r.Date.Compact())
		line("DTEND;VALUE=DATE:" + r.Date.AddDays(1).Compact())
		line("SUMMARY:" + escapeText(summary))
		line("CATEGORIES:Licence renewal," + escapeText(r.Level)) // comma separates categories
		line("TRANSP:TRANSPARENT")
		line("BEGIN:VALARM")
		line("ACTION:DISPLAY")
		line("DESCRIPTION:" + escapeText(summary))
		line("TRIGGER:PT9H") // 09:00 on the day
		line("END:VALARM")
		line("END:VEVENT")
	}
	line("END:VCALENDAR")
	_, err := io.WriteString(w, b.String())
	return err
}

func uidStage(stage string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(stage) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() >= 24 {
			break
		}
	}
	return b.String()
}

// escapeText escapes a TEXT value: backslash, semicolon, comma and newline.
func escapeText(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", "").Replace(s)
}

// fold ends a content line with CRLF, folding it at 75 octets without
// splitting a UTF-8 character; continuation lines start with one space.
func fold(s string) string {
	var b strings.Builder
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8Start(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut])
		b.WriteString("\r\n ")
		s = s[cut:]
		limit = 74 // the leading space counts
	}
	b.WriteString(s)
	b.WriteString("\r\n")
	return b.String()
}

func utf8Start(c byte) bool { return c&0xC0 != 0x80 }
