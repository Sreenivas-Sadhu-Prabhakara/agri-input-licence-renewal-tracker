package licence

import (
	"fmt"
	"time"
)

// Kind names one sort of licence. The presets below are starting points: each
// carries the instrument it comes from, the office that issues it, and — where
// we could state one with confidence — an indicative validity. Where we could
// not, it ships none and the owner types in the date on their own paper.
type Kind string

const (
	INSeed  Kind = "in-seed"
	INFert  Kind = "in-fert"
	INPest  Kind = "in-pest"
	INOther Kind = "in-other"
	PHFert  Kind = "ph-fpa-fert"
	PHPest  Kind = "ph-fpa-pest"
	PHMayor Kind = "ph-mayor"
	PHBrgy  Kind = "ph-brgy"
	PHOther Kind = "ph-other"
)

const checkRules = "check current rules"

// Preset is everything the tool knows about a kind of licence before the owner
// has typed anything in.
type Preset struct {
	Kind         Kind   `json:"kind"`
	Jurisdiction string `json:"jurisdiction"` // "IN" or "PH"
	Currency     string `json:"currency"`
	Title        string `json:"title"`
	Authority    string `json:"authority"`
	Law          string `json:"law"`

	// ValidityMonths is an indicative term; 0 means none is shipped.
	ValidityMonths int    `json:"validityMonths"`
	CalendarYear   bool   `json:"calendarYear"` // runs to 31 December of the year issued
	ValidityBasis  string `json:"validityBasis"`

	LeadDays   int    `json:"leadDays"`  // apply this many days before expiry
	GraceDays  int    `json:"graceDays"` // days after expiry still counted as a renewal window
	GraceLabel string `json:"graceLabel"`
	// RenewInWindow: the renewal is lodged inside the window after expiry,
	// not before it (a Philippine permit renewed in January).
	RenewInWindow bool `json:"renewInWindow"`

	Items         []string `json:"items"`    // the renewal checklist
	Requires      []Kind   `json:"requires"` // licences that must be current to file this one
	RequiresBasis string   `json:"requiresBasis"`
	HasSources    bool     `json:"hasSources"` // carries principal / source-of-supply certificates
	Note          string   `json:"note"`
}

var presets = []Preset{
	{
		Kind: INSeed, Jurisdiction: "IN", Currency: "INR",
		Title:          "Seed dealer licence",
		Authority:      "State licensing authority for seed — usually the district or block agriculture office",
		Law:            "Seeds (Control) Order, 1983, made under the Essential Commodities Act, 1955",
		ValidityMonths: 36,
		ValidityBasis:  "Indicative: three years is the term commonly stated for a seed dealer licence — " + checkRules + "; the date on your licence wins",
		LeadDays:       30,
		Items: []string{
			"Renewal application in your state's prescribed form, signed by the proprietor or partner",
			"Copy of the current licence",
			"Renewal fee paid — challan or online receipt",
			"Source (principal) certificate from each seed producer or company whose seed you sell",
			"Proof of the sale premises and godown — ownership papers or rent agreement",
			"Stock register and sale bills up to date, ready for inspection",
			"Identity and address proof of the proprietor or partners",
			"Recent passport-size photographs",
		},
		HasSources: true,
		Note:       "Selling a variety from a company not endorsed on the licence is the commonest inspection finding — keep the source certificates current.",
	},
	{
		Kind: INFert, Jurisdiction: "IN", Currency: "INR",
		Title:         "Fertiliser dealer authorisation (FCO)",
		Authority:     "State notified registering authority for fertiliser — usually the district agriculture office",
		Law:           "Fertiliser (Control) Order, 1985 (FCO), made under the Essential Commodities Act, 1955",
		ValidityBasis: "No term shipped: it depends on your state and on the FCO as currently amended — enter the date on your certificate (" + checkRules + ")",
		LeadDays:      30,
		Items: []string{
			"Application in your state's prescribed form for renewal or amendment",
			"Copy of the current authorisation / registration certificate",
			"Fee paid — challan or online receipt",
			"Source certificate from each manufacturer, importer or pool handler whose fertiliser you sell",
			"Proof of the sale premises and godown",
			"Stock register, and the stock-and-price display board kept up",
			"Proof of the dealer's qualification or training, if your state requires it (" + checkRules + ")",
			"Point-of-sale device details for subsidised fertiliser, if your state asks (" + checkRules + ")",
			"Identity and address proof of the proprietor or partners",
		},
		HasSources: true,
	},
	{
		Kind: INPest, Jurisdiction: "IN", Currency: "INR",
		Title:         "Insecticide sale licence",
		Authority:     "State licensing officer for insecticides — usually the agriculture department",
		Law:           "Insecticides Act, 1968 and Insecticides Rules, 1971; products registered by the Central Insecticides Board and Registration Committee (CIB&RC)",
		ValidityBasis: "No term shipped: enter the date on your licence (" + checkRules + ")",
		LeadDays:      30,
		Items: []string{
			"Application in the prescribed form for renewal or for adding products",
			"Copy of the current licence",
			"Fee paid — challan or online receipt",
			"Principal certificate from each registrant or manufacturer whose products you stock",
			"List of products stocked with their CIB&RC registration numbers",
			"Storage details — a separate store away from food and feed",
			"Stock and sale register up to date",
			"Proof of the qualification of the person selling, if required (" + checkRules + ")",
			"Identity and address proof of the proprietor or partners",
		},
		HasSources: true,
	},
	{
		Kind: INOther, Jurisdiction: "IN", Currency: "INR",
		Title:         "Other licence (India)",
		Authority:     "The office named on the licence",
		Law:           "As printed on the licence",
		ValidityBasis: "Enter the date on your licence",
		LeadDays:      30,
		Items: []string{
			"Renewal application",
			"Copy of the current licence",
			"Fee paid — receipt",
		},
		Note: "Use for a trade licence, a Shops and Establishments registration or anything else your premises holds.",
	},
	{
		Kind: PHFert, Jurisdiction: "PH", Currency: "PHP",
		Title:          "FPA licence — fertilizer handler",
		Authority:      "Fertilizer and Pesticide Authority — your regional office or provincial field officer",
		Law:            "Presidential Decree No. 1144 (1977), which created the Fertilizer and Pesticide Authority, and FPA rules",
		ValidityMonths: 12,
		ValidityBasis:  "Indicative: one year — " + checkRules + " with the FPA; the date on your licence wins",
		LeadDays:       30,
		Items: []string{
			"Application form for renewal, with your category (distributor, dealer or retailer)",
			"Copy of the current FPA licence",
			"Fee payment receipt",
			"Current Mayor's / business permit",
			"DTI business-name, SEC or CDA registration",
			"List of products carried with their FPA product registration numbers and suppliers",
			"Photos of the store and storage area, and a location sketch",
			"Inventory and sales records",
		},
		Requires:      []Kind{PHMayor},
		RequiresBasis: "Convention: FPA renewal requirements commonly include the current business permit — " + checkRules + " with your FPA office",
	},
	{
		Kind: PHPest, Jurisdiction: "PH", Currency: "PHP",
		Title:          "FPA licence — pesticide handler",
		Authority:      "Fertilizer and Pesticide Authority — your regional office or provincial field officer",
		Law:            "Presidential Decree No. 1144 (1977), which created the Fertilizer and Pesticide Authority, and FPA rules",
		ValidityMonths: 12,
		ValidityBasis:  "Indicative: one year — " + checkRules + " with the FPA; the date on your licence wins",
		LeadDays:       30,
		Items: []string{
			"Application form for renewal, with your category (distributor, dealer or retailer)",
			"Copy of the current FPA licence",
			"Fee payment receipt",
			"Current Mayor's / business permit",
			"DTI business-name, SEC or CDA registration",
			"Certificate of the pesticide handler's training, if required for your category (" + checkRules + ")",
			"List of products carried with their FPA product registration numbers and suppliers",
			"Photos of the store and the separate pesticide storage area, and a location sketch",
			"Inventory and sales records",
		},
		Requires:      []Kind{PHMayor},
		RequiresBasis: "Convention: FPA renewal requirements commonly include the current business permit — " + checkRules + " with your FPA office",
	},
	{
		Kind: PHMayor, Jurisdiction: "PH", Currency: "PHP",
		Title:         "Mayor's / business permit",
		Authority:     "City or municipal Business Permits and Licensing Office (BPLO)",
		Law:           "Local Government Code of 1991 (Republic Act No. 7160)",
		CalendarYear:  true,
		ValidityBasis: "Runs for the calendar year; local fees accrue on 1 January and are payable within the first twenty days of January (RA 7160 s. 167) — your city may extend the deadline",
		GraceDays:     20,
		GraceLabel:    "January renewal window (RA 7160 s. 167) — pay before it closes to avoid the surcharge",
		RenewInWindow: true,
		Items: []string{
			"Barangay business clearance for the year",
			"Previous year's business permit",
			"Sworn declaration of gross sales or receipts for the previous year",
			"Community tax certificate (cedula)",
			"Fire safety inspection certificate — Fire Code of the Philippines (Republic Act No. 9514)",
			"Other local clearances your city lists (sanitary, zoning) — " + checkRules,
		},
		Requires:      []Kind{PHBrgy},
		RequiresBasis: "Republic Act No. 7160, s. 152: no business permit is issued without a clearance from the barangay where the business is located",
	},
	{
		Kind: PHBrgy, Jurisdiction: "PH", Currency: "PHP",
		Title:         "Barangay business clearance",
		Authority:     "Barangay hall where the business is located",
		Law:           "Local Government Code of 1991 (Republic Act No. 7160), s. 152",
		CalendarYear:  true,
		ValidityBasis: "Issued for the calendar year as a step to the business permit — " + checkRules + " with your barangay",
		GraceDays:     20,
		GraceLabel:    "January renewal window — needed before the business permit",
		RenewInWindow: true,
		Items: []string{
			"Application for barangay business clearance",
			"Previous clearance",
			"Community tax certificate (cedula)",
			"Fee payment receipt",
		},
	},
	{
		Kind: PHOther, Jurisdiction: "PH", Currency: "PHP",
		Title:         "Other licence (Philippines)",
		Authority:     "The office named on the licence",
		Law:           "As printed on the licence",
		ValidityBasis: "Enter the date on your licence",
		LeadDays:      30,
		Items: []string{
			"Renewal application",
			"Copy of the current licence",
			"Fee payment receipt",
		},
		Note: "Use for a BIR registration, a seed-related registration or anything else your store holds.",
	},
}

// Presets returns every kind the tool knows, India first.
func Presets() []Preset { return append([]Preset(nil), presets...) }

// PresetFor finds a kind's preset.
func PresetFor(k Kind) (Preset, error) {
	for _, p := range presets {
		if p.Kind == k {
			return p, nil
		}
	}
	return Preset{}, fmt.Errorf("%q is not a kind of licence this tool knows", k)
}

// Season is a busy window in the farm year, given as a day-of-year span that
// may wrap past 31 December. A licence that runs out inside one halts trade
// at the worst moment, so the tool pulls its renewal ahead of the window.
type Season struct {
	Name         string   `json:"name"`
	Jurisdiction string   `json:"jurisdiction"`
	From         MonthDay `json:"from"`
	To           MonthDay `json:"to"`
}

// DefaultSeasons are conventions, labelled so in the interface, for the owner
// to replace with the weeks their own counter is busiest.
func DefaultSeasons() []Season {
	md := func(m time.Month, d int) MonthDay { return MonthDay{Month: m, Day: d} }
	return []Season{
		{Name: "Kharif sowing", Jurisdiction: "IN", From: md(time.June, 1), To: md(time.July, 31)},
		{Name: "Rabi sowing", Jurisdiction: "IN", From: md(time.October, 15), To: md(time.December, 15)},
		{Name: "Wet-season planting", Jurisdiction: "PH", From: md(time.May, 15), To: md(time.July, 15)},
		{Name: "Dry-season planting", Jurisdiction: "PH", From: md(time.November, 15), To: md(time.January, 15)},
	}
}

// DefaultTiers are reminder stages in days before expiry: early enough to
// gather certificates from suppliers, then the last comfortable moment, then
// an emergency. A convention of this tool, not of any authority.
func DefaultTiers() []int { return []int{90, 60, 30, 7} }
