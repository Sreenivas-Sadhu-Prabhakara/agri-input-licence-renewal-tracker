package licence

import (
	"fmt"
	"sort"
)

// Status of a licence on a given day, worst first.
const (
	StatusExpired = "expired" // past expiry and past any late window
	StatusGrace   = "grace"   // past expiry, inside the late or renewal window
	StatusUnknown = "unknown" // no expiry date recorded or computable
	StatusFinal   = "final"   // inside the last reminder stage
	StatusDue     = "due"     // inside an earlier reminder stage
	StatusOK      = "ok"
	StatusNone    = "none" // does not expire
)

var statusRank = map[string]int{
	StatusExpired: 0, StatusGrace: 1, StatusUnknown: 2, StatusFinal: 3,
	StatusDue: 4, StatusOK: 5, StatusNone: 6,
}

// Terms resolves the term, lead and grace a licence actually runs on: the
// owner's override if set, otherwise the preset's.
func Terms(l Licence) (validityMonths, leadDays, graceDays int) {
	p := Effective(l)
	validityMonths, leadDays, graceDays = p.ValidityMonths, p.LeadDays, p.GraceDays
	if l.ValidityMonths != nil {
		validityMonths = *l.ValidityMonths
	}
	if l.LeadDays != nil {
		leadDays = *l.LeadDays
	}
	if l.GraceDays != nil {
		graceDays = *l.GraceDays
	}
	return
}

// Expiry is the last valid day of the licence: the printed date if the owner
// gave one; else 31 December of the issue year for a calendar-year permit with
// no term override; else the issue date plus the term. Zero if none of these
// can be known, or if the licence does not expire.
func Expiry(l Licence) Date {
	if l.NoExpiry {
		return Date{}
	}
	if !l.ExpiresOn.IsZero() {
		return l.ExpiresOn
	}
	if l.IssuedOn.IsZero() {
		return Date{}
	}
	p := Effective(l)
	if p.CalendarYear && l.ValidityMonths == nil {
		return NewDate(l.IssuedOn.Year(), 12, 31)
	}
	months, _, _ := Terms(l)
	if months <= 0 {
		return Date{}
	}
	return TermEnd(l.IssuedOn, months)
}

// SeasonClash is a busy window the licence runs out inside. RenewBefore is the
// day the renewal should be lodged so the new licence is in hand before the
// window opens.
type SeasonClash struct {
	Season      string `json:"season"`
	Opens       Date   `json:"opens"`
	Closes      Date   `json:"closes"`
	RenewBefore Date   `json:"renewBefore"`
}

// occurrence finds the run of a season that contains day, if any. A season
// that wraps the year (November to January) is tried both starting in day's
// year and in the year before.
func occurrence(s Season, day Date) (Date, Date, bool) {
	for _, y := range []int{day.Year() - 1, day.Year()} {
		opens := s.From.In(y)
		closes := s.To.In(y)
		if closes.Before(opens) {
			closes = s.To.In(y + 1)
		}
		if !day.Before(opens) && !day.After(closes) {
			return opens, closes, true
		}
	}
	return Date{}, Date{}, false
}

// Clash reports the first season (for the licence's jurisdiction) that its
// expiry falls inside.
func Clash(expiry Date, jurisdiction string, seasons []Season, leadDays int) *SeasonClash {
	if expiry.IsZero() {
		return nil
	}
	for _, s := range seasons {
		if s.Jurisdiction != jurisdiction {
			continue
		}
		if opens, closes, ok := occurrence(s, expiry); ok {
			return &SeasonClash{Season: s.Name, Opens: opens, Closes: closes, RenewBefore: opens.AddDays(-leadDays)}
		}
	}
	return nil
}

// Readiness is how much of the renewal bundle is gathered. A line counts as
// done if it is ticked or a document is attached to it.
type Readiness struct {
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Missing []string `json:"missing"`
}

func ReadinessOf(l Licence) Readiness {
	items := Checklist(l)
	done := make([]bool, len(items))
	for _, t := range l.Ticks {
		if t >= 0 && t < len(done) {
			done[t] = true
		}
	}
	for _, d := range l.Docs {
		if d.Item >= 0 && d.Item < len(done) {
			done[d.Item] = true
		}
	}
	out := Readiness{Total: len(items), Missing: []string{}}
	for i, ok := range done {
		if ok {
			out.Done++
		} else {
			out.Missing = append(out.Missing, items[i])
		}
	}
	return out
}

// Row is a licence as the board shows it on a given day.
type Row struct {
	Licence   Licence      `json:"licence"`
	Title     string       `json:"title"`
	Authority string       `json:"authority"`
	Law       string       `json:"law"`
	Currency  string       `json:"currency"`
	Fee       string       `json:"fee"` // formatted expected renewal fee, empty if none
	Expires   Date         `json:"expires"`
	Computed  bool         `json:"computed"` // expiry worked out, not typed from the paper
	ApplyBy   Date         `json:"applyBy"`
	ActBy     Date         `json:"actBy"` // the earlier of apply-by and the season's renew-before
	GraceEnds Date         `json:"graceEnds"`
	DaysLeft  *int         `json:"daysLeft"`
	Status    string       `json:"status"`
	Colour    string       `json:"colour"`
	Message   string       `json:"message"`
	PastActBy bool         `json:"pastActBy"`
	Season    *SeasonClash `json:"season"`
	Readiness Readiness    `json:"readiness"`
	// Items, ValidityBasis and RequiresBasis come from the preset the licence
	// actually runs on (see Effective), so the page never rebuilds them.
	Items         []string `json:"items"`
	ValidityBasis string   `json:"validityBasis"`
	RequiresBasis string   `json:"requiresBasis"`
	// SurchargePct is the FPA late surcharge on the fees if filed today: 50
	// within one month after expiry, 100 after that, else 0.
	SurchargePct int      `json:"surchargePct"`
	Blockers     []string `json:"blockers"`
	SourceWarn   []string `json:"sourceWarnings"`
}

// Evaluate works out one licence's row as of a day, against the rest of the
// register (for prerequisites) and the owner's tiers and seasons.
func (r *Register) Evaluate(l Licence, asOf Date) Row {
	p := Effective(l)
	_, lead, grace := Terms(l)
	row := Row{
		Licence: l, Title: p.Title, Authority: p.Authority, Law: p.Law, Currency: p.Currency,
		Readiness: ReadinessOf(l), Blockers: []string{}, SourceWarn: []string{},
		Items: Checklist(l), ValidityBasis: p.ValidityBasis, RequiresBasis: p.RequiresBasis,
	}
	if l.Label != "" {
		row.Title = l.Label
	}
	if l.Authority != "" {
		row.Authority = l.Authority
	}
	if l.FeeMinor > 0 {
		row.Fee = FormatMinor(l.FeeMinor, p.Currency)
	}
	row.Expires = Expiry(l)
	row.Computed = !row.Expires.IsZero() && l.ExpiresOn.IsZero()

	switch {
	case l.NoExpiry:
		row.Status, row.Message = StatusNone, "Does not expire"
	case row.Expires.IsZero():
		row.Status, row.Message = StatusUnknown, "No expiry date recorded — type in the date on the licence"
	default:
		days := asOf.DaysUntil(row.Expires)
		row.DaysLeft = &days
		if grace > 0 {
			row.GraceEnds = row.Expires.AddDays(grace)
		}
		row.ApplyBy = row.Expires.AddDays(-lead)
		if l.LeadDays == nil && p.LeadMonths > 0 {
			row.ApplyBy = row.Expires.AddMonths(-p.LeadMonths)
			lead = row.ApplyBy.DaysUntil(row.Expires)
		}
		if p.RenewInWindow && grace > 0 {
			row.ApplyBy = row.GraceEnds.AddDays(-lead)
		}
		row.ActBy = row.ApplyBy
		// A permit whose renewal window is fixed by law cannot be renewed
		// early to dodge a busy season, so seasons only move the others.
		if !p.RenewInWindow {
			row.Season = Clash(row.Expires, p.Jurisdiction, r.Seasons, lead)
			if row.Season != nil && l.LeadDays == nil && p.LeadMonths > 0 {
				row.Season.RenewBefore = row.Season.Opens.AddMonths(-p.LeadMonths)
			}
		}
		if row.Season != nil && row.Season.RenewBefore.Before(row.ActBy) {
			row.ActBy = row.Season.RenewBefore
		}
		row.Status, row.Message = r.statusFor(days, grace, p)
		row.PastActBy = days >= 0 && asOf.After(row.ActBy) && l.FiledOn.IsZero()
		// A lodge-by date further out than the first reminder stage (FPA's
		// three months, or a season pull-ahead) must not leave a passed date
		// reading green "in time".
		if row.PastActBy && row.Status == StatusOK {
			row.Status = StatusDue
			row.Message += " — the lodge-by date, " + row.ActBy.String() + ", has passed"
		}
		if p.LateSurcharge && days < 0 && l.FiledOn.IsZero() {
			row.SurchargePct = 50
			if asOf.After(row.Expires.AddMonths(1)) {
				row.SurchargePct = 100
			}
			row.Message += fmt.Sprintf(" — filing now adds a %d%% surcharge on the fees (FPA Citizen's Charter: 50%% within a month of expiry, 100%% after)", row.SurchargePct)
			if l.FeeMinor > 0 {
				row.Message += ": " + FormatMinor(withSurcharge(l.FeeMinor, row.SurchargePct), p.Currency) + " in all"
			}
		}
	}
	if !l.FiledOn.IsZero() && (row.Status == StatusExpired || row.Status == StatusGrace) {
		row.Message += " — renewal lodged on " + l.FiledOn.String() + "; confirm with the office whether you may keep selling meanwhile"
	} else if !l.FiledOn.IsZero() && row.Status != StatusNone {
		row.Message += " — renewal lodged on " + l.FiledOn.String()
	}
	row.Colour = colourOf(row.Status)
	row.Blockers = r.blockers(l, p, row, asOf)
	row.SourceWarn = sourceWarnings(l, row.Expires, asOf)
	return row
}

func (r *Register) statusFor(days, grace int, p Preset) (string, string) {
	switch {
	case days < 0 && -days <= grace:
		label := p.GraceLabel
		if label == "" {
			label = "late renewal window"
		}
		return StatusGrace, fmt.Sprintf("Expired %d day(s) ago — %s, %d day(s) left in it", -days, label, grace+days)
	case days < 0:
		return StatusExpired, fmt.Sprintf("Expired %d day(s) ago", -days)
	}
	tiers := normaliseTiers(r.Tiers)
	if len(tiers) > 0 && days <= tiers[len(tiers)-1] {
		return StatusFinal, fmt.Sprintf("Expires in %d day(s) — inside the last reminder stage", days)
	}
	if len(tiers) > 0 && days <= tiers[0] {
		return StatusDue, fmt.Sprintf("Expires in %d day(s)", days)
	}
	return StatusOK, fmt.Sprintf("Expires in %d day(s)", days)
}

func colourOf(status string) string {
	switch status {
	case StatusExpired, StatusGrace, StatusFinal:
		return "red"
	case StatusDue, StatusUnknown:
		return "amber"
	case StatusOK:
		return "green"
	}
	return "grey"
}

// blockers names prerequisite licences at the same premises that are missing,
// already lapsed, or will lapse before this one has to be filed.
func (r *Register) blockers(l Licence, p Preset, row Row, asOf Date) []string {
	out := []string{}
	for _, need := range p.Requires {
		np, _ := PresetFor(need)
		var found *Licence
		for i := range r.Licences {
			if r.Licences[i].Kind == need && r.Licences[i].Premises == l.Premises && r.Licences[i].ID != l.ID {
				found = &r.Licences[i]
				break
			}
		}
		if found == nil {
			out = append(out, fmt.Sprintf("Needs a current %s, and none is on the register for these premises", np.Title))
			continue
		}
		exp := Expiry(*found)
		switch {
		case found.NoExpiry:
		case exp.IsZero():
			out = append(out, fmt.Sprintf("Needs a current %s, whose expiry is not recorded", np.Title))
		case exp.Before(asOf):
			out = append(out, fmt.Sprintf("Needs a current %s, which expired on %s", np.Title, exp))
		case !row.ActBy.IsZero() && exp.Before(row.ActBy):
			out = append(out, fmt.Sprintf("Needs a current %s, which expires on %s — before this renewal is due to be lodged on %s", np.Title, exp, row.ActBy))
		}
	}
	return out
}

// sourceWarnings flags principal / source certificates that have lapsed, or
// will lapse while the licence is still running.
func sourceWarnings(l Licence, expiry Date, asOf Date) []string {
	out := []string{}
	for _, s := range l.Sources {
		switch {
		case s.ValidUntil.IsZero():
		case s.ValidUntil.Before(asOf):
			out = append(out, fmt.Sprintf("Source certificate from %s lapsed on %s — confirm with your licensing office before selling its products", s.Company, s.ValidUntil))
		case !expiry.IsZero() && s.ValidUntil.Before(expiry):
			out = append(out, fmt.Sprintf("Source certificate from %s runs out on %s, before the licence does", s.Company, s.ValidUntil))
		}
	}
	return out
}

// Board evaluates every licence, worst first, then soonest first.
func (r *Register) Board(asOf Date) []Row {
	rows := make([]Row, 0, len(r.Licences))
	for _, l := range r.Licences {
		rows = append(rows, r.Evaluate(l, asOf))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if statusRank[a.Status] != statusRank[b.Status] {
			return statusRank[a.Status] < statusRank[b.Status]
		}
		if a.DaysLeft != nil && b.DaysLeft != nil && *a.DaysLeft != *b.DaysLeft {
			return *a.DaysLeft < *b.DaysLeft
		}
		return a.Title < b.Title
	})
	return rows
}

// Counts tallies a board by colour.
type Counts struct {
	Red   int `json:"red"`
	Amber int `json:"amber"`
	Green int `json:"green"`
	Grey  int `json:"grey"`
}

func Summarise(rows []Row) Counts {
	var c Counts
	for _, row := range rows {
		switch row.Colour {
		case "red":
			c.Red++
		case "amber":
			c.Amber++
		case "green":
			c.Green++
		default:
			c.Grey++
		}
	}
	return c
}

// Reminder is one staged nudge for one licence.
type Reminder struct {
	Date      Date   `json:"date"`
	LicenceID string `json:"licenceId"`
	Title     string `json:"title"`
	Premises  string `json:"premises"`
	Stage     string `json:"stage"`
	Level     string `json:"level"` // early, act, urgent
}

// Stages lists every reminder for a licence's current term, in date order:
// each tier before expiry, the act-by date (apply-by, or earlier if a busy
// season forces it), the expiry day itself and the close of any late window.
// A licence whose renewal is already lodged gets only the expiry and window
// reminders, so the owner chases the office rather than starting again.
func (r *Register) Stages(row Row) []Reminder {
	if row.Expires.IsZero() {
		return nil
	}
	l := row.Licence
	mk := func(d Date, stage, level string) Reminder {
		return Reminder{Date: d, LicenceID: l.ID, Title: row.Title, Premises: l.Premises, Stage: stage, Level: level}
	}
	out := []Reminder{}
	if l.FiledOn.IsZero() {
		tiers := normaliseTiers(r.Tiers)
		for i, t := range tiers {
			level := "early"
			if i == len(tiers)-1 {
				level = "urgent"
			}
			out = append(out, mk(row.Expires.AddDays(-t), fmt.Sprintf("%d days before expiry — %d of %d", t, i+1, len(tiers)), level))
		}
		stage := "Lodge the renewal by today"
		if row.Season != nil && row.ActBy.Equal(row.Season.RenewBefore) && row.ActBy.Before(row.ApplyBy) {
			stage = fmt.Sprintf("Lodge the renewal by today — the licence runs out during %s (opens %s)", row.Season.Season, row.Season.Opens)
		}
		out = append(out, mk(row.ActBy, stage, "act"))
	}
	out = append(out, mk(row.Expires, "Expires today — last valid day", "urgent"))
	if !row.GraceEnds.IsZero() && (!l.FiledOn.IsZero() || !row.GraceEnds.Equal(row.ActBy)) {
		out = append(out, mk(row.GraceEnds, "Late / renewal window closes today", "urgent"))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// Upcoming gathers reminders across the register falling from `from` through
// `days` days after it.
func (r *Register) Upcoming(from Date, days int) []Reminder {
	until := from.AddDays(days)
	out := []Reminder{}
	for _, row := range r.Board(from) {
		for _, rem := range r.Stages(row) {
			if !rem.Date.Before(from) && !rem.Date.After(until) {
				out = append(out, rem)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// withSurcharge adds pct percent to a fee in minor units, rounding half up.
func withSurcharge(fee int64, pct int) int64 {
	return fee + (fee*int64(pct)+50)/100
}

// FeeTotal is the expected renewal spend in one currency.
type FeeTotal struct {
	Currency  string `json:"currency"`
	Minor     int64  `json:"minor"`
	Formatted string `json:"formatted"`
	Licences  int    `json:"licences"`
}

// FeesDue sums the renewal fees of licences that have to be acted on from
// `from` through `days` days after it — including any already overdue —
// separately per currency, since rupees and pesos never add.
func (r *Register) FeesDue(from Date, days int) []FeeTotal {
	until := from.AddDays(days)
	byCur := map[string]*FeeTotal{}
	for _, row := range r.Board(from) {
		if row.ActBy.IsZero() || row.ActBy.After(until) || !row.Licence.FiledOn.IsZero() || row.Status == StatusNone {
			continue
		}
		t := byCur[row.Currency]
		if t == nil {
			t = &FeeTotal{Currency: row.Currency}
			byCur[row.Currency] = t
		}
		t.Minor += withSurcharge(row.Licence.FeeMinor, row.SurchargePct)
		t.Licences++
	}
	out := []FeeTotal{}
	for _, cur := range []string{"INR", "PHP"} {
		if t := byCur[cur]; t != nil {
			t.Formatted = FormatMinor(t.Minor, cur)
			out = append(out, *t)
		}
	}
	return out
}
