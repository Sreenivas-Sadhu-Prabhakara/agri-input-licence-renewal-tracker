package licence

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Business is who the register belongs to, printed on every document pack.
type Business struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// Source is one principal or source-of-supply certificate endorsed on a
// licence: the company whose seed, fertiliser or pesticide the dealer may
// sell under it, and the day that certificate runs out.
type Source struct {
	Company    string `json:"company"`
	Products   string `json:"products"`
	ValidUntil Date   `json:"validUntil"`
}

// Doc is a scanned document kept beside the data file. Item is the index of the
// checklist line it answers, or -1 for a general attachment. File is the name
// on disk, chosen by the tool and never by the uploader.
type Doc struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	File    string `json:"file"`
	Item    int    `json:"item"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	AddedOn Date   `json:"addedOn"`
}

// Term is a past period of a licence, kept when it is marked renewed.
type Term struct {
	Number    string `json:"number"`
	IssuedOn  Date   `json:"issuedOn"`
	ExpiresOn Date   `json:"expiresOn"`
	RenewedOn Date   `json:"renewedOn"`
}

// Licence is one licence the dealer holds at one set of premises.
type Licence struct {
	ID        string `json:"id"`
	Kind      Kind   `json:"kind"`
	Label     string `json:"label"`    // the owner's own name, required for "other"
	Number    string `json:"number"`   // as printed
	Premises  string `json:"premises"` // a branch; empty means the main shop
	Authority string `json:"authority"`
	Region    string `json:"region"` // Indian state or Philippine region, free text

	IssuedOn  Date `json:"issuedOn"`
	ExpiresOn Date `json:"expiresOn"` // as printed; wins over any computed date
	NoExpiry  bool `json:"noExpiry"`

	// Overrides of the preset; nil keeps the preset's value.
	ValidityMonths *int `json:"validityMonths,omitempty"`
	LeadDays       *int `json:"leadDays,omitempty"`
	GraceDays      *int `json:"graceDays,omitempty"`

	FeeMinor int64 `json:"feeMinor"` // expected renewal fee, paise or centavos

	FiledOn     Date     `json:"filedOn"` // renewal application lodged
	Ticks       []int    `json:"ticks"`   // checklist indexes ticked done
	CustomItems []string `json:"customItems"`
	Sources     []Source `json:"sources"`
	Docs        []Doc    `json:"docs"`
	History     []Term   `json:"history"`
	Notes       string   `json:"notes"`
}

// Register is the whole data file.
type Register struct {
	Business Business  `json:"business"`
	Tiers    []int     `json:"tiers"`
	Seasons  []Season  `json:"seasons"`
	Licences []Licence `json:"licences"`
}

// New is an empty register with the default tiers and seasons.
func New() *Register {
	return &Register{Tiers: DefaultTiers(), Seasons: DefaultSeasons(), Licences: []Licence{}}
}

// Normalise repairs what an old or hand-edited file may lack.
func (r *Register) Normalise() {
	if len(r.Tiers) == 0 {
		r.Tiers = DefaultTiers()
	}
	if r.Seasons == nil {
		r.Seasons = DefaultSeasons()
	}
	if r.Licences == nil {
		r.Licences = []Licence{}
	}
	r.Tiers = normaliseTiers(r.Tiers)
}

func normaliseTiers(in []int) []int {
	out := append([]int(nil), in...)
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

// ValidateTiers refuses reminder stages that cannot be meant.
func ValidateTiers(tiers []int) error {
	if len(tiers) == 0 || len(tiers) > 6 {
		return errors.New("give between one and six reminder stages")
	}
	seen := map[int]bool{}
	for _, t := range tiers {
		if t < 1 || t > 730 {
			return fmt.Errorf("a reminder stage of %d days is outside 1 to 730", t)
		}
		if seen[t] {
			return fmt.Errorf("the reminder stage %d is given twice", t)
		}
		seen[t] = true
	}
	return nil
}

// ValidateSeasons checks the busy windows.
func ValidateSeasons(seasons []Season) error {
	if len(seasons) > 12 {
		return errors.New("twelve seasons at most")
	}
	for _, s := range seasons {
		if strings.TrimSpace(s.Name) == "" {
			return errors.New("every season needs a name")
		}
		if s.Jurisdiction != "IN" && s.Jurisdiction != "PH" {
			return fmt.Errorf("season %q: jurisdiction must be IN or PH", s.Name)
		}
		if s.From.Month == 0 || s.To.Month == 0 {
			return fmt.Errorf("season %q needs a from and a to day", s.Name)
		}
	}
	return nil
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic("no randomness available: " + err.Error()) // crypto/rand does not fail on supported platforms
	}
	return hex.EncodeToString(b)
}

func clean(s string, max int, field string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		return "", fmt.Errorf("%s is longer than %d characters", field, max)
	}
	return s, nil
}

func checkRange(p *int, lo, hi int, field string) error {
	if p != nil && (*p < lo || *p > hi) {
		return fmt.Errorf("%s must be between %d and %d", field, lo, hi)
	}
	return nil
}

// validate checks a licence as the owner sent it and tidies its text fields.
// It never touches the register, so a refused edit changes nothing.
func (l *Licence) validate() error {
	preset, err := PresetFor(l.Kind)
	if err != nil {
		return err
	}
	fields := []struct {
		p     *string
		max   int
		label string
	}{
		{&l.Label, 120, "the name"}, {&l.Number, 80, "the licence number"},
		{&l.Premises, 80, "the premises"}, {&l.Authority, 160, "the issuing office"},
		{&l.Region, 80, "the state or region"}, {&l.Notes, 2000, "the notes"},
	}
	for _, f := range fields {
		if *f.p, err = clean(*f.p, f.max, f.label); err != nil {
			return err
		}
	}
	if (l.Kind == INOther || l.Kind == PHOther) && l.Label == "" {
		return errors.New("give this licence a name, since it is not one of the presets")
	}
	if err := checkRange(l.ValidityMonths, 1, 240, "the validity in months"); err != nil {
		return err
	}
	if err := checkRange(l.LeadDays, 0, 365, "the lead time in days"); err != nil {
		return err
	}
	if err := checkRange(l.GraceDays, 0, 365, "the late window in days"); err != nil {
		return err
	}
	if l.FeeMinor < 0 || l.FeeMinor > maxMinor {
		return errors.New("the renewal fee is out of range")
	}
	if !l.IssuedOn.IsZero() && !l.ExpiresOn.IsZero() && l.ExpiresOn.Before(l.IssuedOn) {
		return fmt.Errorf("the licence expires on %s, before it was issued on %s", l.ExpiresOn, l.IssuedOn)
	}
	if len(l.CustomItems) > 30 || len(l.Sources) > 200 {
		return errors.New("too many checklist lines or source certificates")
	}
	items := []string{}
	for _, item := range l.CustomItems {
		if item, err = clean(item, 200, "a checklist line"); err != nil {
			return err
		}
		if item != "" {
			items = append(items, item)
		}
	}
	l.CustomItems = items
	for i := range l.Sources {
		s := &l.Sources[i]
		if s.Company, err = clean(s.Company, 120, "a source company"); err != nil {
			return err
		}
		if s.Products, err = clean(s.Products, 400, "a source's products"); err != nil {
			return err
		}
		if s.Company == "" {
			return errors.New("every source certificate needs the company's name")
		}
	}
	total := len(preset.Items) + len(l.CustomItems)
	ticks := []int{}
	seen := map[int]bool{}
	for _, t := range l.Ticks {
		if t >= 0 && t < total && !seen[t] {
			seen[t] = true
			ticks = append(ticks, t)
		}
	}
	sort.Ints(ticks)
	l.Ticks = ticks
	if l.Sources == nil {
		l.Sources = []Source{}
	}
	return nil
}

// Find returns the licence with the given id.
func (r *Register) Find(id string) (Licence, bool) {
	i := r.index(id)
	if i < 0 {
		return Licence{}, false
	}
	return r.Licences[i], true
}

func (r *Register) index(id string) int {
	for i, l := range r.Licences {
		if l.ID == id {
			return i
		}
	}
	return -1
}

// Put adds a licence, or replaces the one with the same id. Documents and
// history are owned by the tool, not the form, so an edit keeps the stored ones.
func (r *Register) Put(in Licence) (Licence, error) {
	if err := in.validate(); err != nil {
		return Licence{}, err
	}
	if in.ID == "" {
		in.ID = newID()
		in.Docs, in.History = []Doc{}, []Term{}
		r.Licences = append(r.Licences, in)
		return in, nil
	}
	i := r.index(in.ID)
	if i < 0 {
		return Licence{}, fmt.Errorf("no licence %q is on the register", in.ID)
	}
	in.Docs, in.History = r.Licences[i].Docs, r.Licences[i].History
	r.Licences[i] = in
	return in, nil
}

// Remove deletes a licence and returns it so its documents can be cleaned up.
func (r *Register) Remove(id string) (Licence, bool) {
	i := r.index(id)
	if i < 0 {
		return Licence{}, false
	}
	gone := r.Licences[i]
	r.Licences = append(r.Licences[:i], r.Licences[i+1:]...)
	return gone, true
}

// SetTick marks one checklist line done or not done.
func (r *Register) SetTick(id string, item int, done bool) (Licence, error) {
	i := r.index(id)
	if i < 0 {
		return Licence{}, fmt.Errorf("no licence %q is on the register", id)
	}
	l := &r.Licences[i]
	if item < 0 || item >= len(Checklist(*l)) {
		return Licence{}, fmt.Errorf("there is no checklist line %d", item)
	}
	ticks := []int{}
	for _, t := range l.Ticks {
		if t != item {
			ticks = append(ticks, t)
		}
	}
	if done {
		ticks = append(ticks, item)
		sort.Ints(ticks)
	}
	l.Ticks = ticks
	return *l, nil
}

// AddDoc records a stored document against a licence.
func (r *Register) AddDoc(id string, doc Doc) (Licence, error) {
	i := r.index(id)
	if i < 0 {
		return Licence{}, fmt.Errorf("no licence %q is on the register", id)
	}
	l := &r.Licences[i]
	if doc.Item < -1 || doc.Item >= len(Checklist(*l)) {
		return Licence{}, fmt.Errorf("there is no checklist line %d", doc.Item)
	}
	if len(l.Docs) >= 100 {
		return Licence{}, errors.New("a licence can carry at most 100 documents")
	}
	l.Docs = append(l.Docs, doc)
	return *l, nil
}

// RemoveDoc forgets a document and returns it so the file can be deleted.
func (r *Register) RemoveDoc(id, docID string) (Doc, error) {
	i := r.index(id)
	if i < 0 {
		return Doc{}, fmt.Errorf("no licence %q is on the register", id)
	}
	l := &r.Licences[i]
	for j, d := range l.Docs {
		if d.ID == docID {
			l.Docs = append(l.Docs[:j], l.Docs[j+1:]...)
			return d, nil
		}
	}
	return Doc{}, fmt.Errorf("no document %q on that licence", docID)
}

// Renew closes the current term into the history and starts the next one. The
// new expiry is the one printed on the renewed licence; if it is not given the
// tool computes it from the preset or override term. Ticks and the filed date
// are cleared because they belonged to the renewal just finished; documents
// stay, since many (premises proof, registrations) carry over.
func (r *Register) Renew(id string, newNumber string, newIssued, newExpiry, renewedOn Date) (Licence, error) {
	i := r.index(id)
	if i < 0 {
		return Licence{}, fmt.Errorf("no licence %q is on the register", id)
	}
	l := r.Licences[i]
	old := Expiry(l)
	if newIssued.IsZero() {
		if old.IsZero() {
			return Licence{}, errors.New("give the issue date of the renewed licence")
		}
		newIssued = old.AddDays(1)
	}
	next := l
	next.History = append(append([]Term(nil), l.History...), Term{Number: l.Number, IssuedOn: l.IssuedOn, ExpiresOn: old, RenewedOn: renewedOn})
	if n := strings.TrimSpace(newNumber); n != "" {
		next.Number = n
	}
	next.IssuedOn, next.ExpiresOn = newIssued, newExpiry
	next.FiledOn, next.Ticks = Date{}, []int{}
	if err := next.validate(); err != nil {
		return Licence{}, err
	}
	if !l.NoExpiry && Expiry(next).IsZero() {
		return Licence{}, errors.New("give the expiry date printed on the renewed licence")
	}
	r.Licences[i] = next
	return next, nil
}

// Checklist is the renewal checklist for a licence: the preset's lines for its
// kind, then the owner's own.
func Checklist(l Licence) []string {
	p, _ := PresetFor(l.Kind)
	return append(append([]string{}, p.Items...), l.CustomItems...)
}
