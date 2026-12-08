package licence

import (
	"fmt"
	"strconv"
	"strings"
)

// Money is held in integer minor units — paise or centavos — so a fee typed as
// 1,250.50 is 125050 and no sum of fees ever picks up a binary-float error.

// maxMinor caps an amount at ten billion in major units, far past any licence
// fee, so arithmetic on a sum of them cannot overflow.
const maxMinor = 1_000_000_000_000

// ParseMinor reads an amount like "1,250.50", "₹ 600" or "1500" into minor
// units. At most two decimal places; negative amounts are refused.
func ParseMinor(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	for _, sym := range []string{"₹", "₱", "Rs.", "Rs", "PHP", "INR"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, sym))
	}
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, nil
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if hasDot && (len(frac) == 0 || len(frac) > 2) {
		return 0, fmt.Errorf("%q: give an amount with at most two decimal places", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if !digits(whole) || !digits(frac) {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > maxMinor/100 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	return w*100 + f, nil
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// FormatMinor writes minor units with the currency's symbol and grouping:
// Indian lakh grouping for INR (₹1,23,456.00), thousands for PHP (₱123,456.00).
func FormatMinor(minor int64, currency string) string {
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	whole := strconv.FormatInt(minor/100, 10)
	symbol := currency + " "
	switch currency {
	case "INR":
		symbol, whole = "₹", groupIndian(whole)
	case "PHP":
		symbol, whole = "₱", groupThousands(whole)
	default:
		whole = groupThousands(whole)
	}
	return fmt.Sprintf("%s%s%s.%02d", sign, symbol, whole, minor%100)
}

func groupThousands(s string) string {
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func groupIndian(s string) string {
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	for i := len(head) - 2; i > 0; i -= 2 {
		head = head[:i] + "," + head[i:]
	}
	return head + "," + tail
}
