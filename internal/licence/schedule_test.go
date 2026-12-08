package licence

import (
	"strings"
	"testing"
)

func ip(n int) *int { return &n }

func mustPut(t *testing.T, r *Register, l Licence) Licence {
	t.Helper()
	saved, err := r.Put(l)
	if err != nil {
		t.Fatalf("Put(%+v): %v", l, err)
	}
	return saved
}

func TestExpiryResolution(t *testing.T) {
	cases := []struct {
		name string
		l    Licence
		want string
	}{
		{"printed date wins", Licence{Kind: INSeed, IssuedOn: d("2024-04-01"), ExpiresOn: d("2026-12-31")}, "2026-12-31"},
		{"seed preset three years", Licence{Kind: INSeed, IssuedOn: d("2024-04-01")}, "2027-03-31"},
		{"override term", Licence{Kind: INSeed, IssuedOn: d("2024-04-01"), ValidityMonths: ip(60)}, "2029-03-31"},
		{"FCO ships no term", Licence{Kind: INFert, IssuedOn: d("2024-04-01")}, ""},
		{"FCO with owner's term", Licence{Kind: INFert, IssuedOn: d("2024-04-01"), ValidityMonths: ip(36)}, "2027-03-31"},
		{"mayor's permit runs the calendar year", Licence{Kind: PHMayor, IssuedOn: d("2026-01-14")}, "2026-12-31"},
		{"FPA indicative one year", Licence{Kind: PHPest, IssuedOn: d("2025-08-10")}, "2026-08-09"},
		{"no expiry", Licence{Kind: INOther, Label: "GST", NoExpiry: true, ExpiresOn: d("2026-01-01")}, ""},
		{"nothing known", Licence{Kind: INPest}, ""},
	}
	for _, c := range cases {
		if got := Expiry(c.l).String(); got != c.want {
			t.Errorf("%s: Expiry = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestStatusBoundaries(t *testing.T) {
	r := New() // tiers 90, 60, 30, 7
	l := mustPut(t, r, Licence{Kind: INPest, ExpiresOn: d("2026-03-31")})
	cases := []struct {
		asOf, status, colour string
	}{
		{"2025-12-30", StatusOK, "green"},    // 91 days
		{"2025-12-31", StatusDue, "amber"},   // 90 days: first tier
		{"2026-03-23", StatusDue, "amber"},   // 8 days
		{"2026-03-24", StatusFinal, "red"},   // 7 days: last tier
		{"2026-03-31", StatusFinal, "red"},   // expiry day is still valid
		{"2026-04-01", StatusExpired, "red"}, // the day after is not
	}
	for _, c := range cases {
		row := r.Evaluate(l, d(c.asOf))
		if row.Status != c.status || row.Colour != c.colour {
			t.Errorf("as of %s: %s/%s, want %s/%s (%s)", c.asOf, row.Status, row.Colour, c.status, c.colour, row.Message)
		}
	}
}

func TestMayorsPermitJanuaryWindow(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: PHMayor, IssuedOn: d("2026-01-10")})
	row := r.Evaluate(l, d("2027-01-20"))
	if row.Status != StatusGrace || row.GraceEnds.String() != "2027-01-20" {
		t.Fatalf("20 January should be inside the window: %+v", row)
	}
	if !strings.Contains(row.Message, "s. 167") {
		t.Errorf("message should name the rule: %s", row.Message)
	}
	if row := r.Evaluate(l, d("2027-01-21")); row.Status != StatusExpired {
		t.Fatalf("21 January should be expired, got %s", row.Status)
	}
}

func TestOwnerGraceOverride(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: INSeed, ExpiresOn: d("2026-05-31"), GraceDays: ip(30)})
	if row := r.Evaluate(l, d("2026-06-30")); row.Status != StatusGrace {
		t.Fatalf("got %s", row.Status)
	}
	if row := r.Evaluate(l, d("2026-07-01")); row.Status != StatusExpired {
		t.Fatalf("got %s", row.Status)
	}
}

func TestSeasonPullsRenewalForward(t *testing.T) {
	r := New()
	// Seed licence running out 30 June, in the middle of Kharif sowing (1 Jun – 31 Jul).
	l := mustPut(t, r, Licence{Kind: INSeed, ExpiresOn: d("2026-06-30")})
	row := r.Evaluate(l, d("2026-03-01"))
	if row.Season == nil || row.Season.Season != "Kharif sowing" {
		t.Fatalf("expected a Kharif clash, got %+v", row.Season)
	}
	if row.ApplyBy.String() != "2026-05-31" {
		t.Errorf("apply-by = %s", row.ApplyBy)
	}
	if row.Season.RenewBefore.String() != "2026-05-02" || row.ActBy.String() != "2026-05-02" {
		t.Errorf("renew before window = %s, act by = %s; want 2026-05-02", row.Season.RenewBefore, row.ActBy)
	}
	// A licence expiring outside any season acts on its own apply-by.
	l2 := mustPut(t, r, Licence{Kind: INSeed, ExpiresOn: d("2026-09-15")})
	row2 := r.Evaluate(l2, d("2026-03-01"))
	if row2.Season != nil || !row2.ActBy.Equal(row2.ApplyBy) {
		t.Errorf("no clash expected: %+v", row2.Season)
	}
}

func TestSeasonWrappingTheYear(t *testing.T) {
	seasons := DefaultSeasons() // PH dry-season planting 15 Nov – 15 Jan
	for _, exp := range []string{"2026-12-20", "2027-01-10"} {
		c := Clash(d(exp), "PH", seasons, 30)
		if c == nil || c.Season != "Dry-season planting" {
			t.Fatalf("%s: want dry-season clash, got %+v", exp, c)
		}
		if c.Opens.String() != "2026-11-15" || c.Closes.String() != "2027-01-15" {
			t.Errorf("%s: window %s – %s", exp, c.Opens, c.Closes)
		}
	}
	if c := Clash(d("2027-01-16"), "PH", seasons, 30); c != nil {
		t.Errorf("16 Jan is past the window: %+v", c)
	}
	if c := Clash(d("2026-12-20"), "IN", seasons, 30); c != nil {
		t.Errorf("an Indian licence must not match a Philippine season: %+v", c)
	}
}

func TestPastActByAndFiled(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: INPest, ExpiresOn: d("2026-09-30")})
	if row := r.Evaluate(l, d("2026-09-05")); !row.PastActBy {
		t.Fatal("past the 30-day lead, should be flagged")
	}
	l.FiledOn = d("2026-09-01")
	l = mustPut(t, r, l)
	row := r.Evaluate(l, d("2026-09-05"))
	if row.PastActBy || !strings.Contains(row.Message, "lodged on 2026-09-01") {
		t.Fatalf("filed renewal should not be flagged: %+v", row)
	}
	row = r.Evaluate(l, d("2026-10-02"))
	if row.Status != StatusExpired || !strings.Contains(row.Message, "confirm with the office") {
		t.Fatalf("lodged but expired must still read expired: %s %s", row.Status, row.Message)
	}
}

func TestPrerequisiteBlockers(t *testing.T) {
	r := New()
	fpa := mustPut(t, r, Licence{Kind: PHPest, ExpiresOn: d("2026-12-10"), Premises: "Main"})
	row := r.Evaluate(fpa, d("2026-10-01"))
	if len(row.Blockers) != 1 || !strings.Contains(row.Blockers[0], "none is on the register") {
		t.Fatalf("missing mayor's permit should block: %v", row.Blockers)
	}
	// A mayor's permit at a different branch does not count.
	mustPut(t, r, Licence{Kind: PHMayor, IssuedOn: d("2026-01-05"), Premises: "Branch"})
	if row := r.Evaluate(fpa, d("2026-10-01")); len(row.Blockers) != 1 {
		t.Fatalf("other premises should not satisfy: %v", row.Blockers)
	}
	mayor := mustPut(t, r, Licence{Kind: PHMayor, IssuedOn: d("2026-01-05"), Premises: "Main"})
	if row := r.Evaluate(fpa, d("2026-10-01")); len(row.Blockers) != 0 {
		t.Fatalf("current permit should clear the blocker: %v", row.Blockers)
	}
	// The mayor's permit itself needs a barangay clearance.
	if row := r.Evaluate(mayor, d("2026-10-01")); len(row.Blockers) != 1 || !strings.Contains(row.Blockers[0], "Barangay") {
		t.Fatalf("mayor's permit should need a barangay clearance: %v", row.Blockers)
	}
	// FPA licence expiring next February: act-by falls in January after the permit lapsed on 31 Dec.
	fpa.ExpiresOn = d("2027-02-15")
	fpa = mustPut(t, r, fpa)
	row = r.Evaluate(fpa, d("2026-10-01"))
	if len(row.Blockers) != 1 || !strings.Contains(row.Blockers[0], "2026-12-31") {
		t.Fatalf("permit lapsing before act-by should be flagged: %v", row.Blockers)
	}
}

func TestSourceWarnings(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: INPest, ExpiresOn: d("2027-03-31"), Sources: []Source{
		{Company: "Alpha Crop", ValidUntil: d("2026-05-01")},
		{Company: "Beta Agro", ValidUntil: d("2026-12-31")},
		{Company: "Gamma", ValidUntil: d("2028-01-01")},
		{Company: "Delta"},
	}})
	row := r.Evaluate(l, d("2026-06-01"))
	if len(row.SourceWarn) != 2 || !strings.Contains(row.SourceWarn[0], "Alpha Crop lapsed") || !strings.Contains(row.SourceWarn[1], "Beta Agro runs out") {
		t.Fatalf("got %v", row.SourceWarn)
	}
}

func TestReadinessCountsTicksAndDocs(t *testing.T) {
	r := New()
	l := mustPut(t, r, Licence{Kind: PHBrgy, IssuedOn: d("2026-01-02"), Ticks: []int{0, 0, 9, -1}, CustomItems: []string{"  Lease ", ""}})
	if len(l.Ticks) != 1 || len(l.CustomItems) != 1 || l.CustomItems[0] != "Lease" {
		t.Fatalf("ticks/items not cleaned: %+v %+v", l.Ticks, l.CustomItems)
	}
	if _, err := r.AddDoc(l.ID, Doc{ID: "doc1", Name: "lease.pdf", Item: 4}); err != nil {
		t.Fatal(err)
	}
	l, _ = r.Find(l.ID)
	got := ReadinessOf(l)
	if got.Total != 5 || got.Done != 2 || len(got.Missing) != 3 {
		t.Fatalf("readiness = %+v", got)
	}
	if _, err := r.SetTick(l.ID, 5, true); err == nil {
		t.Fatal("tick past the end should fail")
	}
	l, _ = r.SetTick(l.ID, 2, true)
	l, _ = r.SetTick(l.ID, 0, false)
	if ReadinessOf(l).Done != 2 {
		t.Fatalf("after toggles: %+v", ReadinessOf(l))
	}
}

func TestBoardOrderAndCounts(t *testing.T) {
	r := New()
	mustPut(t, r, Licence{Kind: INOther, Label: "GST registration", NoExpiry: true})
	mustPut(t, r, Licence{Kind: INSeed, ExpiresOn: d("2027-06-30")})
	mustPut(t, r, Licence{Kind: INFert})
	mustPut(t, r, Licence{Kind: INPest, ExpiresOn: d("2026-01-31")})
	mustPut(t, r, Licence{Kind: INSeed, Label: "Seed — branch", ExpiresOn: d("2026-02-20"), Premises: "Branch"})
	rows := r.Board(d("2026-02-10"))
	var order []string
	for _, row := range rows {
		order = append(order, row.Status)
	}
	want := "expired,unknown,due,ok,none"
	if strings.Join(order, ",") != want {
		t.Fatalf("order = %v, want %s", order, want)
	}
	c := Summarise(rows)
	if c.Red != 1 || c.Amber != 2 || c.Green != 1 || c.Grey != 1 {
		t.Fatalf("counts = %+v", c)
	}
}

func TestStagesAndUpcoming(t *testing.T) {
	r := New()
	r.Tiers = []int{7, 30}
	l := mustPut(t, r, Licence{Kind: PHMayor, IssuedOn: d("2026-01-05"), Premises: "Main"})
	stages := r.Stages(r.Evaluate(l, d("2026-11-01")))
	var got []string
	for _, s := range stages {
		got = append(got, s.Date.String()+" "+s.Level)
	}
	// 30 and 7 days before 31 Dec, the expiry day, then lodge-by on 20 January:
	// a business permit is renewed inside the January window, and no busy
	// season can pull that earlier.
	want := "2026-12-01 early,2026-12-24 urgent,2026-12-31 urgent,2027-01-20 act"
	if strings.Join(got, ",") != want {
		t.Fatalf("stages = %v\nwant     %s", got, want)
	}
	up := r.Upcoming(d("2026-11-20"), 35)
	if len(up) != 2 || up[0].Date.String() != "2026-12-01" || up[1].Date.String() != "2026-12-24" {
		t.Fatalf("upcoming = %+v", up)
	}
	l.FiledOn = d("2026-11-10")
	l = mustPut(t, r, l)
	if n := len(r.Stages(r.Evaluate(l, d("2026-11-20")))); n != 2 {
		t.Fatalf("lodged renewal should keep only expiry and window close, got %d", n)
	}
}

func TestFeesDueSeparatesCurrencies(t *testing.T) {
	r := New()
	mustPut(t, r, Licence{Kind: INSeed, ExpiresOn: d("2026-04-30"), FeeMinor: 100000})
	mustPut(t, r, Licence{Kind: INPest, ExpiresOn: d("2026-05-15"), FeeMinor: 75050})
	mustPut(t, r, Licence{Kind: INPest, ExpiresOn: d("2028-05-15"), FeeMinor: 99999})
	mustPut(t, r, Licence{Kind: PHPest, ExpiresOn: d("2026-04-10"), FeeMinor: 250000, Premises: "x"})
	mustPut(t, r, Licence{Kind: INFert, ExpiresOn: d("2026-04-30"), FeeMinor: 5000, FiledOn: d("2026-03-01")})
	fees := r.FeesDue(d("2026-03-01"), 90)
	if len(fees) != 2 || fees[0].Formatted != "₹1,750.50" || fees[0].Licences != 2 || fees[1].Formatted != "₱2,500.00" {
		t.Fatalf("fees = %+v", fees)
	}
}
