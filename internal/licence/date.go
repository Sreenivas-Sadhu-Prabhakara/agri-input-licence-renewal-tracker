// Package licence holds the rules of the tracker: which licences an agri-input
// dealer holds, when each runs out, when its renewal has to be started, and
// what has to be in the bundle that goes to the licensing office. It has no
// knowledge of HTTP or files, so every rule here is tested on its own.
package licence

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time of day and no zone. A licence is valid
// through the whole of its expiry date, so day arithmetic is all that matters.
// The zero Date means "not recorded".
type Date struct{ t time.Time }

const layout = "2006-01-02"

// NewDate builds a Date. Out-of-range days normalise the way time.Date does.
func NewDate(year int, month time.Month, day int) Date {
	return Date{time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// Today is the local calendar date of the machine running the tool.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// ParseDate reads YYYY-MM-DD. An empty string is the zero Date, not an error.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.Parse(layout, raw)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return Date{t}, nil
}

func (d Date) IsZero() bool         { return d.t.IsZero() }
func (d Date) Year() int            { return d.t.Year() }
func (d Date) Month() time.Month    { return d.t.Month() }
func (d Date) Day() int             { return d.t.Day() }
func (d Date) Before(o Date) bool   { return d.t.Before(o.t) }
func (d Date) After(o Date) bool    { return d.t.After(o.t) }
func (d Date) Equal(o Date) bool    { return d.t.Equal(o.t) }
func (d Date) AddDays(n int) Date   { return Date{d.t.AddDate(0, 0, n)} }
func (d Date) DaysUntil(o Date) int { return int(o.t.Sub(d.t).Hours() / 24) }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.t.Format(layout)
}

// Compact is the YYYYMMDD form a calendar file wants.
func (d Date) Compact() string { return d.t.Format("20060102") }

func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("a date must be a string in the form YYYY-MM-DD")
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// TermEnd is the last valid day of a term of the given months that started on
// issued: the day before the same calendar day that many months later. When
// that day does not exist (a term starting 31 January, or 29 February), the
// term ends on the last day of the target month. Months must be positive.
func TermEnd(issued Date, months int) Date {
	first := time.Date(issued.Year(), issued.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	y, m := first.Year(), first.Month()
	if issued.Day() > daysIn(y, m) {
		return NewDate(y, m, daysIn(y, m))
	}
	return NewDate(y, m, issued.Day()).AddDays(-1)
}

// AddMonths is the same calendar day n months away, or the last day of that
// month when it has no such day (31 May less 3 months is 28 or 29 February).
func (d Date) AddMonths(n int) Date {
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	y, m := first.Year(), first.Month()
	return NewDate(y, m, min(d.Day(), daysIn(y, m)))
}

// MonthDay is a day of the year without a year, "MM-DD", used for crop-season
// windows that come round every year.
type MonthDay struct {
	Month time.Month
	Day   int
}

// ParseMonthDay reads MM-DD. 29 February is refused: a window edge that only
// exists one year in four would quietly move.
func ParseMonthDay(raw string) (MonthDay, error) {
	t, err := time.Parse("01-02", strings.TrimSpace(raw))
	if err != nil || (t.Month() == time.February && t.Day() == 29) {
		return MonthDay{}, fmt.Errorf("%q is not a day of the year in the form MM-DD", raw)
	}
	return MonthDay{t.Month(), t.Day()}, nil
}

func (m MonthDay) String() string               { return fmt.Sprintf("%02d-%02d", int(m.Month), m.Day) }
func (m MonthDay) In(year int) Date             { return NewDate(year, m.Month, m.Day) }
func (m MonthDay) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

func (m *MonthDay) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("a season edge must be a string in the form MM-DD")
	}
	parsed, err := ParseMonthDay(s)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}
