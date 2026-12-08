package licence

import (
	"encoding/json"
	"testing"
	"time"
)

func d(s string) Date {
	parsed, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return parsed
}

func TestTermEnd(t *testing.T) {
	cases := []struct {
		issued string
		months int
		want   string
	}{
		{"2024-04-01", 36, "2027-03-31"},
		{"2024-02-29", 36, "2027-02-28"}, // anniversary does not exist: last day of month
		{"2023-03-01", 12, "2024-02-29"}, // day before 1 March in a leap year
		{"2024-01-31", 1, "2024-02-29"},
		{"2025-01-31", 1, "2025-02-28"},
		{"2024-06-15", 12, "2025-06-14"},
		{"2024-12-01", 1, "2024-12-31"},
		{"2024-11-30", 3, "2025-02-28"},
	}
	for _, c := range cases {
		if got := TermEnd(d(c.issued), c.months).String(); got != c.want {
			t.Errorf("TermEnd(%s, %d) = %s, want %s", c.issued, c.months, got, c.want)
		}
	}
}

func TestParseDate(t *testing.T) {
	if z, err := ParseDate("  "); err != nil || !z.IsZero() {
		t.Fatalf("blank should be the zero date, got %v %v", z, err)
	}
	for _, bad := range []string{"2024-02-30", "31/01/2024", "2024-1-5"} {
		if _, err := ParseDate(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if got := d("2024-03-01").DaysUntil(d("2024-02-28")); got != -2 {
		t.Errorf("DaysUntil across leap day = %d, want -2", got)
	}
}

func TestDateJSONRoundTrip(t *testing.T) {
	type wrap struct {
		A Date `json:"a"`
		B Date `json:"b"`
	}
	raw, err := json.Marshal(wrap{A: d("2026-07-01")})
	if err != nil || string(raw) != `{"a":"2026-07-01","b":""}` {
		t.Fatalf("marshal = %s %v", raw, err)
	}
	var back wrap
	if err := json.Unmarshal(raw, &back); err != nil || !back.A.Equal(d("2026-07-01")) || !back.B.IsZero() {
		t.Fatalf("unmarshal = %+v %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"a":"2026-13-01"}`), &back); err == nil {
		t.Fatal("month 13 should be refused")
	}
}

func TestMonthDay(t *testing.T) {
	m, err := ParseMonthDay("11-15")
	if err != nil || m.Month != time.November || m.Day != 15 || m.String() != "11-15" {
		t.Fatalf("got %+v %v", m, err)
	}
	for _, bad := range []string{"02-29", "13-01", "1115", ""} {
		if _, err := ParseMonthDay(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestParseMinor(t *testing.T) {
	cases := map[string]int64{
		"1,250.50": 125050, "₹ 600": 60000, "₱1500": 150000, "0.5": 50, ".75": 75,
		"1,00,000": 10000000, "": 0, "Rs. 12.3": 1230,
	}
	for in, want := range cases {
		got, err := ParseMinor(in)
		if err != nil || got != want {
			t.Errorf("ParseMinor(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"-5", "1.234", "12a", "1.", "99999999999999"} {
		if _, err := ParseMinor(bad); err == nil {
			t.Errorf("ParseMinor(%q) should fail", bad)
		}
	}
}

func TestFormatMinor(t *testing.T) {
	cases := []struct {
		minor int64
		cur   string
		want  string
	}{
		{12345600, "INR", "₹1,23,456.00"},
		{1234567890, "INR", "₹1,23,45,678.90"},
		{99900, "INR", "₹999.00"},
		{12345600, "PHP", "₱123,456.00"},
		{5, "PHP", "₱0.05"},
		{-150, "INR", "-₹1.50"},
	}
	for _, c := range cases {
		if got := FormatMinor(c.minor, c.cur); got != c.want {
			t.Errorf("FormatMinor(%d, %s) = %s, want %s", c.minor, c.cur, got, c.want)
		}
	}
}

func TestMoneyIsExactOverManyFees(t *testing.T) {
	// 0.10 added a thousand times is exactly 100.00 in minor units.
	var sum int64
	for i := 0; i < 1000; i++ {
		v, _ := ParseMinor("0.10")
		sum += v
	}
	if FormatMinor(sum, "PHP") != "₱100.00" {
		t.Fatalf("sum = %d", sum)
	}
}
