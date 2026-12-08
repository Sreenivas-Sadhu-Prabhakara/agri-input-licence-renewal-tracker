# Agri-Input Licence Renewal Tracker

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer: <https://sreenivas-sadhu-prabhakara.github.io/agri-input-licence-renewal-tracker/>

## What it does

A single dealer juggles seed, fertiliser (FCO) and insecticide licences in India, or FPA dealer licences and local permits in the Philippines, each with its own validity and paperwork. A lapsed one halts sales mid-season. This tool:

- **Stores each licence with its scans** — number, premises, dates, issuing office, source/principal certificates, and attached PDF/JPEG/PNG/WebP scans kept in a folder beside the data file.
- **Computes renewal dates** — expiry (printed date wins; otherwise issue date + term, or 31 December for calendar-year permits), the **lodge-by** date (expiry less lead time), and pulls it ahead of a **busy season** if the licence would lapse inside one.
- **Stages reminders** — at each tier before expiry (90/60/30/7 days by default), on the lodge-by date, the expiry day and when a late/renewal window closes; exported as an **iCalendar (.ics)** file for your own calendar to alert you. No network.
- **Generates a jurisdiction-specific renewal checklist and document pack** — per-kind checklist you tick or answer with a scan; one-click **zip** with a cover sheet (dates, checklist state, which file answers which line, source certificates, warnings) plus every attached scan.
- Flags **prerequisites** (business permit needs a barangay clearance; FPA renewal commonly needs the business permit) at the same premises, and **lapsed source certificates**.
- Totals expected **renewal fees** due in the look-ahead window, per currency, in integer paise/centavos.

## Who it's for

Agri-input retail and wholesale dealers — seed, fertiliser and crop-protection shops — in India and the Philippines, including dealers with more than one branch.

## The named rules it implements

| Jurisdiction | Licence | Instrument | What the tool does with it |
|---|---|---|---|
| India | Seed dealer licence | Seeds (Control) Order, 1983, under the Essential Commodities Act, 1955 | Indicative 36-month term (*check current rules*); source certificates tracked |
| India | Fertiliser dealer authorisation | Fertiliser (Control) Order, 1985 (FCO), under the Essential Commodities Act, 1955 | No term shipped — enter the printed date; source certificates tracked |
| India | Insecticide sale licence | Insecticides Act, 1968 and Insecticides Rules, 1971; products registered by CIB&RC | No term shipped; principal certificates and CIB&RC registration numbers in the checklist |
| Philippines | FPA licence (fertilizer / pesticide handler) | Presidential Decree No. 1144 (1977), creating the Fertilizer and Pesticide Authority | Indicative 12-month term (*check current rules*); needs the business permit (convention, labelled) |
| Philippines | Mayor's / business permit | Republic Act No. 7160 (Local Government Code of 1991), s. 167 | Runs to 31 Dec; renewal lodged in the 20-day January window (editable — cities may extend) |
| Philippines | Barangay business clearance | RA 7160, s. 152 | Required before the business permit at the same premises |
| Philippines | Fire safety inspection certificate | Republic Act No. 9514 (Fire Code of the Philippines) | Listed in the business-permit checklist |

Busy seasons (Kharif and Rabi sowing; wet- and dry-season planting) and reminder tiers are **conventions**, editable in Settings.

## Install and run

Go 1.25 or later, standard library only.

```sh
go build -o agri-input-licence-renewal-tracker .
./agri-input-licence-renewal-tracker                      # http://127.0.0.1:8080/
./agri-input-licence-renewal-tracker -addr 127.0.0.1:8137 -data ~/licences.json

gofmt -l . && go vet ./... && go test ./...
```

Data: one JSON file (`-data`, default `./agri-input-licence-renewal-tracker-data.json`) and a `<name>-docs/` folder of scans beside it, both written owner-only and atomically. Back up by copying both.

Layout: `main.go` (flags), `server.go` (stdlib `net/http` JSON API + embedded `web/` UI), `store.go` (JSON file + scans folder), `internal/licence/` (pure rules: dates, terms, seasons, reminders, checklists, ICS, pack, money — with tests), `docs/` (Pages explainer).

## Scope and accuracy — what it does NOT do

- **Not legal advice; files nothing.** It does not connect to any state agriculture licensing portal, the FPA or any LGU system. It makes no outbound network call.
- **Terms are indicative or absent.** Seed (36 months) and FPA (12 months) terms are labelled *check current rules*; FCO and insecticide licences ship no term because we could not state one with confidence for every state. The date printed on the licence always wins, and every term, lead time and late window is overridable per licence.
- **No late-fee or penalty figures, no fee table, no form numbers.** Fees are typed in by you. Checklist lines say "your state's prescribed form" rather than naming a form we could not confirm.
- **Dealer qualification requirements** (training/diploma rules for fertiliser and pesticide dealers) appear only as checklist lines marked *check current rules*.
- **"Sends reminders" means a calendar file.** The tool has no SMS, e-mail or push channel; your calendar app does the alerting from the `.ics` file.
- **A lodged renewal is not a licence.** Marking a renewal as lodged quiets the reminders, but an expired licence still reads expired; ask the office whether you may keep selling meanwhile.
- **Season defaults are conventions**, not crop calendars for your district. Set your own.
- Judgement calls made during the build: the FPA licence is modelled as two kinds (fertilizer handler, pesticide handler) with the category (distributor/dealer/retailer) as a checklist line; calendar-year Philippine permits are never pulled ahead for a season because their January window is fixed by law; scans are stored locally (not only referenced) because the catalog entry asks for "licence with scanned docs".

## Licence

MIT — see [LICENSE](LICENSE).
