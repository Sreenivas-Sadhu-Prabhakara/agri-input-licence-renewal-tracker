package licence

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestICS(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: INSeed, Label: "Seed licence; main, shop", ExpiresOn: d("2026-06-30"), Premises: "Hubballi"})
	rems := r.Stages(r.Evaluate(l, d("2026-01-01")))
	var buf bytes.Buffer
	if err := WriteICS(&buf, "Shree Agro", rems, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(out, "END:VCALENDAR\r\n") {
		t.Fatal("calendar not framed with CRLF")
	}
	if n := strings.Count(out, "BEGIN:VEVENT"); n != len(rems) || n != 6 {
		t.Fatalf("events = %d, reminders = %d", n, len(rems))
	}
	if !strings.Contains(out, `Seed licence\; main\, shop (Hubballi)`) {
		t.Error("text not escaped")
	}
	if !strings.Contains(out, "DTSTART;VALUE=DATE:20260630\r\nDTEND;VALUE=DATE:20260701") {
		t.Error("expiry day event missing")
	}
	for _, line := range strings.Split(out, "\r\n") {
		if len(line) > 75 {
			t.Errorf("unfolded line of %d octets: %q", len(line), line)
		}
	}
	// Unfolding gives back valid UTF-8 even when a fold fell near a multi-byte rune.
	if !utf8.ValidString(strings.ReplaceAll(out, "\r\n ", "")) {
		t.Error("folding split a character")
	}
}

func TestFoldKeepsRunesWhole(t *testing.T) {
	long := "SUMMARY:" + strings.Repeat("₹", 60)
	folded := fold(long)
	for _, part := range strings.Split(strings.TrimSuffix(folded, "\r\n"), "\r\n ") {
		if !utf8.ValidString(part) || len(part) > 75 {
			t.Fatalf("bad fold part %q", part)
		}
	}
	if strings.ReplaceAll(strings.TrimSuffix(folded, "\r\n"), "\r\n ", "") != long {
		t.Fatal("unfold does not round-trip")
	}
}

func TestPackNameIsSafe(t *testing.T) {
	cases := map[Doc]string{
		{ID: "abcdef123", Name: `..\..\evil:name.pdf`, Item: 2}: "03-abcdef-evil_name.pdf",
		{ID: "abcdef123", Name: "../../etc/passwd", Item: -1}:   "00-other-abcdef-passwd",
		{ID: "abc", Name: "..", Item: 0}:                        "01-abc-abc",
	}
	for doc, want := range cases {
		if got := packName(doc); got != want {
			t.Errorf("packName(%q) = %q, want %q", doc.Name, got, want)
		}
	}
}

func TestWritePack(t *testing.T) {
	r := New()
	r.Business = Business{Name: "Shree Agro Kendra", Address: "APMC Yard, Hubballi"}
	l := mustPut(t, r, Licence{Kind: INPest, Number: "KA/INS/123", ExpiresOn: d("2026-06-15"), FeeMinor: 150000,
		Ticks: []int{0}, Sources: []Source{{Company: "Alpha Crop", Products: "Imidacloprid 17.8 SL", ValidUntil: d("2026-03-01")}}})
	if _, err := r.AddDoc(l.ID, Doc{ID: "d1aaaaaa", Name: "licence.pdf", Item: 1, File: "f1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddDoc(l.ID, Doc{ID: "d2bbbbbb", Name: "gone.jpg", Item: -1, File: "f2"}); err != nil {
		t.Fatal(err)
	}
	l, _ = r.Find(l.ID)
	row := r.Evaluate(l, d("2026-05-01"))
	open := func(doc Doc) (io.ReadCloser, error) {
		if doc.File == "f1" {
			return io.NopCloser(strings.NewReader("%PDF-1.4 fake")), nil
		}
		return nil, errors.New("file not found")
	}
	var buf bytes.Buffer
	if err := WritePack(&buf, r.Business, row, d("2026-05-01"), open); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	cover := files["00-CHECKLIST.txt"]
	for _, want := range []string{
		"Shree Agro Kendra", "KA/INS/123", "Insecticides Act, 1968", "₹1,500.00",
		"CHECKLIST (2 of 9 ready)", "[x] 1. Application", "[x] 2. Copy of the current licence",
		"file: 02-d1aaaa-licence.pdf", "[ ] 3. Fee paid", "Alpha Crop lapsed on 2026-03-01",
	} {
		if !strings.Contains(cover, want) {
			t.Errorf("cover lacks %q\n%s", want, cover)
		}
	}
	if files["documents/02-d1aaaa-licence.pdf"] != "%PDF-1.4 fake" {
		t.Error("document not packed")
	}
	if !strings.Contains(files["MISSING.txt"], "gone.jpg") {
		t.Error("unreadable document not reported")
	}
}

func TestRenewRollsTheTerm(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: INSeed, Number: "OLD-1", IssuedOn: d("2023-07-01"), Ticks: []int{0, 1}, FiledOn: d("2026-05-01")})
	next, err := r.Renew(l.ID, "NEW-2", Date{}, Date{}, d("2026-06-20"))
	if err != nil {
		t.Fatal(err)
	}
	if next.Number != "NEW-2" || next.IssuedOn.String() != "2026-07-01" || Expiry(next).String() != "2029-06-30" {
		t.Fatalf("renewed = %+v, expiry %s", next, Expiry(next))
	}
	if len(next.Ticks) != 0 || !next.FiledOn.IsZero() || len(next.History) != 1 || next.History[0].ExpiresOn.String() != "2026-06-30" {
		t.Fatalf("history/ticks not rolled: %+v", next)
	}
	// An FCO authorisation has no shipped term, so the printed expiry is required.
	f := mustPut(t, r, Licence{Kind: INFert, ExpiresOn: d("2026-03-31")})
	if _, err := r.Renew(f.ID, "", Date{}, Date{}, d("2026-03-01")); err == nil {
		t.Fatal("renewal with no knowable expiry should be refused")
	}
	if _, err := r.Renew(f.ID, "", Date{}, d("2029-03-31"), d("2026-03-01")); err != nil {
		t.Fatal(err)
	}
}

func TestPutValidation(t *testing.T) {
	r := New()
	bad := []Licence{
		{Kind: "in-liquor"},
		{Kind: INOther},
		{Kind: INSeed, IssuedOn: d("2026-05-01"), ExpiresOn: d("2026-04-01")},
		{Kind: INSeed, LeadDays: ip(-1)},
		{Kind: INSeed, ValidityMonths: ip(0)},
		{Kind: INSeed, FeeMinor: -1},
		{Kind: INSeed, Sources: []Source{{Company: "  "}}},
		{Kind: INSeed, Number: strings.Repeat("x", 81)},
		{Kind: INSeed, ID: "nope"},
	}
	for _, l := range bad {
		if _, err := r.Put(l); err == nil {
			t.Errorf("Put(%+v) should fail", l)
		}
	}
	if len(r.Licences) != 0 {
		t.Fatal("a refused edit must not touch the register")
	}
	saved := mustPut(t, r, Licence{Kind: INSeed, Number: "  A1  "})
	r.AddDoc(saved.ID, Doc{ID: "x", Item: -1})
	saved.Docs = nil
	saved.Number = "A2"
	saved = mustPut(t, r, saved)
	if saved.Number != "A2" || len(saved.Docs) != 1 {
		t.Fatalf("edit should keep stored docs: %+v", saved)
	}
	if _, ok := r.Remove(saved.ID); !ok || len(r.Licences) != 0 {
		t.Fatal("remove failed")
	}
}

func TestTiersAndSeasonsValidation(t *testing.T) {
	if ValidateTiers([]int{30, 30}) == nil || ValidateTiers(nil) == nil || ValidateTiers([]int{0}) == nil {
		t.Error("bad tiers accepted")
	}
	if err := ValidateTiers([]int{7, 90, 30}); err != nil {
		t.Error(err)
	}
	if err := ValidateSeasons(DefaultSeasons()); err != nil {
		t.Error(err)
	}
	if ValidateSeasons([]Season{{Name: "x", Jurisdiction: "US", From: MonthDay{1, 1}, To: MonthDay{2, 1}}}) == nil {
		t.Error("bad jurisdiction accepted")
	}
	reg := &Register{Tiers: []int{7, 90, 30}}
	reg.Normalise()
	if reg.Tiers[0] != 90 || reg.Tiers[2] != 7 || reg.Licences == nil || len(reg.Seasons) == 0 {
		t.Errorf("normalise = %+v", reg)
	}
}

func TestEveryPresetIsComplete(t *testing.T) {
	for _, p := range Presets() {
		if p.Title == "" || p.Authority == "" || p.Law == "" || p.ValidityBasis == "" || len(p.Items) == 0 {
			t.Errorf("%s is incomplete", p.Kind)
		}
		if p.Currency != map[string]string{"IN": "INR", "PH": "PHP"}[p.Jurisdiction] {
			t.Errorf("%s has currency %s", p.Kind, p.Currency)
		}
		for _, need := range p.Requires {
			if _, err := PresetFor(need); err != nil || p.RequiresBasis == "" {
				t.Errorf("%s requires %s without a basis", p.Kind, need)
			}
		}
	}
}
