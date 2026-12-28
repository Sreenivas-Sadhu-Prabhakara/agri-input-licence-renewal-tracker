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

	LeadDays int `json:"leadDays"` // apply this many days before expiry
	// LeadMonths, when set, wins over LeadDays: apply on the same day this
	// many calendar months before expiry (FPA: three months).
	LeadMonths int `json:"leadMonths,omitempty"`
	// LateSurcharge: filing after expiry adds a surcharge on the fees, 50%
	// within one month of expiry and 100% after (FPA Citizen's Charter).
	LateSurcharge bool   `json:"lateSurcharge,omitempty"`
	GraceDays     int    `json:"graceDays"` // days after expiry still counted as a renewal window
	GraceLabel    string `json:"graceLabel"`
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
		ValidityBasis:  "No FPA category recorded, so worked out as earlier versions of this tool did: one year from issue. A dealer or dealer-repacker licence runs 3 years and the other FPA licences 1 year (FPA Citizen's Charter, 2025 and June 2026); choose the category. The date on your licence wins",
		LeadMonths:     3,
		LateSurcharge:  true,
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
		RequiresBasis: "Earlier versions of this tool assumed every FPA renewal needs the current business permit. The FPA Citizen's Charter lists it only for fertilizer handlers licensed at the central office, not for dealers: choose the category",
	},
	{
		Kind: PHPest, Jurisdiction: "PH", Currency: "PHP",
		Title:          "FPA licence — pesticide handler",
		Authority:      "Fertilizer and Pesticide Authority — your regional office or provincial field officer",
		Law:            "Presidential Decree No. 1144 (1977), which created the Fertilizer and Pesticide Authority, and FPA rules",
		ValidityMonths: 12,
		ValidityBasis:  "No FPA category recorded, so worked out as earlier versions of this tool did: one year from issue. A dealer or dealer-repacker licence runs 3 years and the other FPA licences 1 year (FPA Citizen's Charter, 2025 and June 2026); choose the category. The date on your licence wins",
		LeadMonths:     3,
		LateSurcharge:  true,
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
		RequiresBasis: "Earlier versions of this tool assumed every FPA renewal needs the current business permit. The FPA Citizen's Charter lists it only for fertilizer handlers licensed at the central office, not for dealers: choose the category",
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

// FPA licence categories. The category decides the term and the checklist.
// Sources, both read for this tool on 29 December 2026:
//   - FPA 2026 2nd Edition Citizen's Charter (June 2026), dealer entries 5 and 6,
//     fertilizer handler entries 18 and 19:
//     https://mirrored.fpa-gov.ph/wp-content/uploads/2026/06/Fertilizer_and_Pesticide_Authority__2026_2nd_Edition_Citizens_Charter.pdf
//   - FPA Citizen's Charter FY 2025 External Services (November 2025), dealer
//     entries 16 and 17:
//     https://fpa.da.gov.ph/wp-content/uploads/2025/11/Citizens-Charter-View-Report_FY-2025-External-Services_updated.pdf
//
// Both charters: renew three months before expiry; filed within one month
// after expiry, a 50% surcharge on the fees; later, 100%. The date the 3-year
// dealer term began was not found, so an older licence goes by its printed date.
const (
	FPADealer         = "dealer"
	FPADealerRepacker = "dealer-repacker"
	FPACentral        = "central"
	FPAOther          = "other"
)

// FPACategory is one licence category and what it changes in the preset.
type FPACategory struct {
	Key            string   `json:"key"`
	Label          string   `json:"label"`
	Kinds          []Kind   `json:"kinds"`
	ValidityMonths int      `json:"validityMonths"`
	ValidityBasis  string   `json:"validityBasis"`
	Items          []string `json:"items"`
	Requires       []Kind   `json:"requires"`
	RequiresBasis  string   `json:"requiresBasis"`
}

const (
	fpaJune2026 = "FPA Citizen's Charter, June 2026"
	fpaApp      = "Notarised application form with documentary stamp (original)"
	fpaReg      = "Business registration, photocopy: SEC registration with Articles of Incorporation, DTI business name, or CDA registration"
	fpaFee      = "Licence fee paid"
	fpaAsk      = "Your regional office may still ask for (FPA Citizen's Charter 2025): "
)

var fpaCategories = []FPACategory{
	{
		Key: FPADealer, Label: "Dealer (retail to farmers)", Kinds: []Kind{PHFert, PHPest},
		ValidityMonths: 36,
		ValidityBasis:  "Three years for a fertilizer and/or pesticide dealer (" + fpaJune2026 + "); the date on your licence wins",
		Items: []string{
			fpaApp,
			fpaReg,
			"Risk Appraisal of the warehouse or store, signed by FPA regional field staff (original)",
			"Staff with an active Accredited Safety Dispenser (ASD) accreditation",
			fpaFee + " — DA Administrative Order 13 s. 2000 lists PHP 1,800 (fertilizer), PHP 2,500 (pesticide) or PHP 4,000 (both) for the 3 years; " + checkRules,
			fpaAsk + "an FPA recommendation letter",
			fpaAsk + "the warehouse registration certificate",
			fpaAsk + "a copy of the ASD ID",
		},
	},
	{
		Key: FPADealerRepacker, Label: "Dealer-repacker (fertilizer)", Kinds: []Kind{PHFert},
		ValidityMonths: 36,
		ValidityBasis:  "Three years for a fertilizer dealer-repacker (" + fpaJune2026 + "); the date on your licence wins",
		Items: []string{
			fpaApp,
			fpaReg,
			"Sample of the packaging material and label",
			fpaFee,
		},
	},
	{
		Key: FPACentral, Label: "Licensed at the FPA central office (manufacturer, importer, exporter, repacker, national distributor and similar)", Kinds: []Kind{PHFert},
		ValidityMonths: 12,
		ValidityBasis:  "One year for a fertilizer handler licensed at the central office (" + fpaJune2026 + "); the date on your licence wins",
		Items: []string{
			"Application and documents for your category, as listed in the " + fpaJune2026 + " — " + checkRules,
			"Current Mayor's / business permit",
			fpaFee,
		},
		Requires:      []Kind{PHMayor},
		RequiresBasis: "The " + fpaJune2026 + " lists the Mayor's permit for fertilizer handlers licensed at the central office",
	},
	{
		Key: FPAOther, Label: "Other (area distributor, pest control operator, mango flower inducer or contractor, warehouse registration)", Kinds: []Kind{PHFert, PHPest},
		ValidityMonths: 12,
		ValidityBasis:  "One year (" + fpaJune2026 + "); the date on your licence wins",
		Items: []string{
			"Application and documents for your category, as listed in the " + fpaJune2026 + " — " + checkRules,
			fpaFee,
		},
	},
}

// FPACategories lists the categories, for the form.
func FPACategories() []FPACategory { return append([]FPACategory(nil), fpaCategories...) }

// IsFPA reports whether a kind is an FPA licence.
func IsFPA(k Kind) bool { return k == PHFert || k == PHPest }

func fpaCategory(kind Kind, key string) (FPACategory, bool) {
	for _, c := range fpaCategories {
		if c.Key == key {
			for _, k := range c.Kinds {
				if k == kind {
					return c, true
				}
			}
		}
	}
	return FPACategory{}, false
}

// Effective is the preset a licence actually runs on: its kind's preset, with
// its FPA category applied. An FPA licence saved before categories existed
// has none and keeps the earlier term and checklist, so its ticks and
// attachments still point at the right lines; the board flags it.
func Effective(l Licence) Preset {
	p, _ := PresetFor(l.Kind)
	if !IsFPA(l.Kind) {
		return p
	}
	c, ok := fpaCategory(l.Kind, l.Category)
	if !ok {
		return p
	}
	p.ValidityMonths, p.ValidityBasis = c.ValidityMonths, c.ValidityBasis
	p.Items = append([]string(nil), c.Items...)
	p.Requires, p.RequiresBasis = c.Requires, c.RequiresBasis
	return p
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
