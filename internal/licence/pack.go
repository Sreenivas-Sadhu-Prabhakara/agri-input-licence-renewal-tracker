package licence

import (
	"archive/zip"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// OpenDoc opens a stored document's bytes for the pack.
type OpenDoc func(Doc) (io.ReadCloser, error)

// Cover is the plain-text cover sheet of a renewal pack: who, which licence,
// which dates, the jurisdiction's checklist with each line's state and the
// file that answers it, prerequisites and source certificates.
func Cover(b Business, row Row, asOf Date) string {
	l := row.Licence
	p, _ := PresetFor(l.Kind)
	var s strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&s, format+"\n", a...) }
	w("RENEWAL PACK — %s", row.Title)
	w("Prepared %s with the Agri-Input Licence Renewal Tracker (Open MSME)", asOf)
	w("")
	if b.Name != "" {
		w("Business:   %s", b.Name)
	}
	if b.Address != "" {
		w("Address:    %s", b.Address)
	}
	if l.Premises != "" {
		w("Premises:   %s", l.Premises)
	}
	if l.Region != "" {
		w("State/region: %s", l.Region)
	}
	w("Licence no: %s", orDash(l.Number))
	w("Issued by:  %s", row.Authority)
	w("Under:      %s", row.Law)
	w("Issued on:  %s", orDash(l.IssuedOn.String()))
	exp := orDash(row.Expires.String())
	if row.Computed {
		exp += " (computed from the term — check against the licence)"
	}
	w("Expires:    %s", exp)
	if !row.ActBy.IsZero() {
		w("Lodge by:   %s", row.ActBy)
	}
	if row.Season != nil {
		w("Season:     runs out during %s (%s to %s) — renew before %s", row.Season.Season, row.Season.Opens, row.Season.Closes, row.Season.RenewBefore)
	}
	if l.FeeMinor > 0 {
		w("Expected fee: %s", FormatMinor(l.FeeMinor, p.Currency))
	}
	w("Status:     %s", row.Message)
	w("")
	w("CHECKLIST (%d of %d ready)", row.Readiness.Done, row.Readiness.Total)
	items := Checklist(l)
	ticked := map[int]bool{}
	for _, t := range l.Ticks {
		ticked[t] = true
	}
	files := map[int][]string{}
	for _, d := range l.Docs {
		files[d.Item] = append(files[d.Item], packName(d))
	}
	for i, item := range items {
		mark := "[ ]"
		if ticked[i] || len(files[i]) > 0 {
			mark = "[x]"
		}
		w("%s %d. %s", mark, i+1, item)
		for _, f := range files[i] {
			w("        file: %s", f)
		}
	}
	if len(files[-1]) > 0 {
		w("")
		w("OTHER ATTACHED FILES")
		for _, f := range files[-1] {
			w("    %s", f)
		}
	}
	if len(l.Sources) > 0 {
		w("")
		w("SOURCE / PRINCIPAL CERTIFICATES ENDORSED")
		for _, src := range l.Sources {
			w("  - %s: %s (valid until %s)", src.Company, orDash(src.Products), orDash(src.ValidUntil.String()))
		}
	}
	if len(row.Blockers)+len(row.SourceWarn) > 0 {
		w("")
		w("WATCH OUT")
		for _, x := range append(append([]string{}, row.Blockers...), row.SourceWarn...) {
			w("  ! %s", x)
		}
		if p.RequiresBasis != "" {
			w("    (basis: %s)", p.RequiresBasis)
		}
	}
	w("")
	w("Validity basis: %s", p.ValidityBasis)
	w("This checklist is a planning aid drawn from commonly listed requirements. Confirm")
	w("the current list, forms and fees with the issuing office before you file.")
	return strings.ReplaceAll(s.String(), "\n", "\r\n") // opens cleanly in Notepad too
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// packName is a document's name inside the zip: its checklist line number, then
// the uploaded name with anything that could escape the folder stripped out.
func packName(d Doc) string {
	name := path.Base(strings.ReplaceAll(d.Name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`:*?"<>|/`, r) {
			return '_'
		}
		return r
	}, name)
	if name == "" || name == "." || name == ".." {
		name = d.ID
	}
	prefix := "00-other"
	if d.Item >= 0 {
		prefix = fmt.Sprintf("%02d", d.Item+1)
	}
	return fmt.Sprintf("%s-%s-%s", prefix, d.ID[:min(6, len(d.ID))], name)
}

// WritePack writes the renewal pack as a zip: the cover sheet and every
// attached document. A document that cannot be opened is listed in a
// MISSING.txt rather than failing the whole pack.
func WritePack(w io.Writer, b Business, row Row, asOf Date, open OpenDoc) error {
	z := zip.NewWriter(w)
	modified := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 12, 0, 0, 0, time.UTC)
	add := func(name string) (io.Writer, error) {
		return z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
	}
	cover, err := add("00-CHECKLIST.txt")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(cover, Cover(b, row, asOf)); err != nil {
		return err
	}
	missing := []string{}
	for _, d := range row.Licence.Docs {
		rc, err := open(d)
		if err != nil {
			missing = append(missing, fmt.Sprintf("%s: %v", d.Name, err))
			continue
		}
		f, err := add("documents/" + packName(d))
		if err == nil {
			_, err = io.Copy(f, rc)
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		f, err := add("MISSING.txt")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(f, "These attached documents could not be read from disk:\r\n"+strings.Join(missing, "\r\n")+"\r\n"); err != nil {
			return err
		}
	}
	return z.Close()
}
