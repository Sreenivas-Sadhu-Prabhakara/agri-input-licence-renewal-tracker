package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/agri-input-licence-renewal-tracker/internal/licence"
)

type harness struct {
	t    *testing.T
	srv  *Server
	dir  string
	data string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	dir := t.TempDir()
	data := filepath.Join(dir, "dealer-data.json")
	store, err := OpenStore(data)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<title>ui</title>")}}
	srv := NewServer(store, ui)
	srv.now = func() licence.Date { d, _ := licence.ParseDate("2026-05-01"); return d }
	return &harness{t: t, srv: srv, dir: dir, data: data}
}

func (h *harness) do(method, path string, body io.Reader, headers ...string) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest(method, path, body)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.srv.ServeHTTP(rec, req)
	return rec
}

func (h *harness) json(method, path string, in any, want int, out any) {
	h.t.Helper()
	var body io.Reader
	if in != nil {
		raw, _ := json.Marshal(in)
		body = bytes.NewReader(raw)
	}
	rec := h.do(method, path, body)
	if rec.Code != want {
		h.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			h.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

var pdf = []byte("%PDF-1.4\n1 0 obj << >> endobj\n%%EOF\n")

func TestEndToEnd(t *testing.T) {
	h := newHarness(t)

	var st stateResponse
	h.json("GET", "/api/state", nil, 200, &st)
	if len(st.Presets) != 9 || len(st.Licences) != 0 || st.Today.String() != "2026-05-01" {
		t.Fatalf("initial state = %+v", st)
	}
	if _, err := os.Stat(h.data); err == nil {
		t.Fatal("reading must not create the data file")
	}

	var seed licence.Licence
	h.json("PUT", "/api/licence", map[string]any{
		"kind": "in-seed", "number": "KA/DHR/SD/42", "issuedOn": "2023-06-16", "fee": "1,000.50",
		"sources": []map[string]string{{"company": "Alpha Seeds", "validUntil": "2026-04-01"}},
	}, 200, &seed)
	if seed.ID == "" || seed.FeeMinor != 100050 {
		t.Fatalf("saved = %+v", seed)
	}
	h.json("PUT", "/api/licence", map[string]any{"kind": "in-seed", "fee": "12.345"}, 400, nil)
	h.json("PUT", "/api/licence", map[string]any{"kind": "in-seed", "surprise": 1}, 400, nil)

	var board boardResponse
	h.json("GET", "/api/board?asOf=2026-05-01", nil, 200, &board)
	if len(board.Rows) != 1 {
		t.Fatalf("rows = %+v", board.Rows)
	}
	row := board.Rows[0]
	// Issued 16 Jun 2023, three years: runs to 15 Jun 2026, inside Kharif sowing.
	if row.Expires.String() != "2026-06-15" || !row.Computed || row.Season == nil || row.ActBy.String() != "2026-05-02" {
		t.Fatalf("row = %+v season %+v", row, row.Season)
	}
	if row.Status != licence.StatusDue || len(row.SourceWarn) != 1 || board.Counts.Amber != 1 {
		t.Fatalf("status %s, warnings %v", row.Status, row.SourceWarn)
	}
	if len(board.Fees) != 1 || board.Fees[0].Formatted != "₹1,000.50" {
		t.Fatalf("fees = %+v", board.Fees)
	}
	if len(board.Upcoming) == 0 || board.Upcoming[0].Date.String() != "2026-05-02" {
		t.Fatalf("upcoming = %+v", board.Upcoming)
	}

	// tick, upload a scan against line 2, and a refused upload
	h.json("PUT", "/api/tick", map[string]any{"id": seed.ID, "item": 0, "done": true}, 200, nil)
	rec := h.do("POST", "/api/doc?id="+seed.ID+"&item=1&name=licence%20scan.pdf", bytes.NewReader(pdf))
	if rec.Code != 200 {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body.String())
	}
	var withDoc licence.Licence
	_ = json.Unmarshal(rec.Body.Bytes(), &withDoc)
	if len(withDoc.Docs) != 1 || withDoc.Docs[0].Size != int64(len(pdf)) || len(withDoc.Docs[0].SHA256) != 64 {
		t.Fatalf("doc = %+v", withDoc.Docs)
	}
	doc := withDoc.Docs[0]
	if rec := h.do("POST", "/api/doc?id="+seed.ID+"&name=x.html", strings.NewReader("<html><script>alert(1)</script>")); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("html upload = %d", rec.Code)
	}
	if rec := h.do("POST", "/api/doc?id=nope&name=x.pdf", bytes.NewReader(pdf)); rec.Code != 400 {
		t.Fatalf("upload to missing licence = %d", rec.Code)
	}
	entries, _ := os.ReadDir(filepath.Join(h.dir, "dealer-data-docs"))
	if len(entries) != 1 {
		t.Fatalf("docs folder should hold exactly the one accepted scan, has %d", len(entries))
	}

	rec = h.do("GET", "/api/doc?id="+seed.ID+"&doc="+doc.ID, nil)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), pdf) || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("download = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// the pack
	rec = h.do("GET", "/api/pack.zip?id="+seed.ID+"&asOf=2026-05-01", nil)
	if rec.Code != 200 {
		t.Fatalf("pack = %d %s", rec.Code, rec.Body.String())
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "00-CHECKLIST.txt,documents/02-"+doc.ID[:6]+"-licence scan.pdf" {
		t.Fatalf("pack holds %v", names)
	}
	if rec := h.do("GET", "/api/pack.zip?id=nope", nil); rec.Code != 404 {
		t.Fatalf("pack for missing licence = %d", rec.Code)
	}

	// calendar
	rec = h.do("GET", "/api/reminders.ics?asOf=2026-05-01", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "DTSTART;VALUE=DATE:20260502") {
		t.Fatalf("ics = %d %s", rec.Code, rec.Body.String())
	}

	// renew rolls the term
	var renewed licence.Licence
	h.json("POST", "/api/renew", map[string]any{"id": seed.ID, "number": "KA/DHR/SD/42-R"}, 200, &renewed)
	if renewed.IssuedOn.String() != "2026-06-16" || len(renewed.History) != 1 || len(renewed.Ticks) != 0 || len(renewed.Docs) != 1 {
		t.Fatalf("renewed = %+v", renewed)
	}

	// settings
	var after stateResponse
	h.json("PUT", "/api/settings", map[string]any{"business": map[string]string{"name": " Shree Agro "}, "tiers": []int{14, 60}}, 200, &after)
	if after.Business.Name != "Shree Agro" || after.Tiers[0] != 60 {
		t.Fatalf("settings = %+v", after)
	}
	h.json("PUT", "/api/settings", map[string]any{"tiers": []int{0}}, 400, nil)
	h.json("PUT", "/api/settings", map[string]any{"seasons": []map[string]string{{"name": "x", "jurisdiction": "IN", "from": "02-30", "to": "03-01"}}}, 400, nil)

	// everything survives a restart
	store2, err := OpenStore(h.data)
	if err != nil {
		t.Fatal(err)
	}
	store2.Read(func(r *licence.Register) {
		if len(r.Licences) != 1 || r.Business.Name != "Shree Agro" || r.Licences[0].Number != "KA/DHR/SD/42-R" {
			t.Fatalf("reloaded = %+v", r)
		}
	})
	if info, _ := os.Stat(h.data); info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v, want 0600", info.Mode().Perm())
	}

	// deleting the doc, then the licence, cleans the folder
	h.json("DELETE", "/api/doc?id="+seed.ID+"&doc="+doc.ID, nil, 200, nil)
	entries, _ = os.ReadDir(filepath.Join(h.dir, "dealer-data-docs"))
	if len(entries) != 0 {
		t.Fatalf("scan not deleted: %v", entries)
	}
	h.json("DELETE", "/api/licence?id="+seed.ID, nil, 200, nil)
	h.json("DELETE", "/api/licence?id="+seed.ID, nil, 404, nil)
}

func TestCrossOriginWritesRefused(t *testing.T) {
	h := newHarness(t)
	body := `{"kind":"in-seed"}`
	if rec := h.do("PUT", "/api/licence", strings.NewReader(body), "Origin", "https://evil.example"); rec.Code != 403 {
		t.Fatalf("cross-origin = %d", rec.Code)
	}
	if rec := h.do("POST", "/api/doc?id=x&name=a.pdf", bytes.NewReader(pdf), "Sec-Fetch-Site", "cross-site"); rec.Code != 403 {
		t.Fatalf("cross-site upload = %d", rec.Code)
	}
	if rec := h.do("PUT", "/api/licence", strings.NewReader(body), "Origin", "http://example.com"); rec.Code != 200 {
		t.Fatalf("same-origin = %d %s", rec.Code, rec.Body.String()) // httptest's Host is example.com
	}
	if rec := h.do("GET", "/api/state", nil, "Origin", "https://evil.example"); rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("reads stay same-origin by the browser's own rules; no CORS header may be sent")
	}
}

func TestOversizeAndBadParams(t *testing.T) {
	h := newHarness(t)
	big := append(append([]byte{}, pdf...), bytes.Repeat([]byte{' '}, maxDocBytes)...)
	if rec := h.do("POST", "/api/doc?id=x&name=a.pdf", bytes.NewReader(big)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize = %d", rec.Code)
	}
	for _, path := range []string{"/api/board?asOf=31-12-2026", "/api/board?days=0", "/api/reminders.ics?days=x"} {
		if rec := h.do("GET", path, nil); rec.Code != 400 {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	if rec := h.do("GET", "/api/doc?id=x&doc=y", nil); rec.Code != 404 {
		t.Errorf("missing doc = %d", rec.Code)
	}
}

func TestStoreRefusesForeignNames(t *testing.T) {
	store, _ := OpenStore(filepath.Join(t.TempDir(), "d.json"))
	for _, name := range []string{"../d.json", "/etc/passwd", "abc.pdf", strings.Repeat("a", 32) + ".exe"} {
		if _, err := store.OpenDoc(name); err == nil {
			t.Errorf("OpenDoc(%q) should be refused", name)
		}
		if err := store.DeleteDoc(name); err == nil {
			t.Errorf("DeleteDoc(%q) should be refused", name)
		}
	}
}

func TestStoreFailedEditLeavesStateAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d.json")
	store, _ := OpenStore(path)
	_ = store.Write(func(r *licence.Register) error { r.Business.Name = "kept"; return nil })
	err := store.Write(func(r *licence.Register) error {
		r.Business.Name = "lost"
		return fs.ErrInvalid
	})
	if err == nil {
		t.Fatal("expected the edit's error")
	}
	store.Read(func(r *licence.Register) {
		if r.Business.Name != "kept" {
			t.Fatalf("memory changed by a failed edit: %q", r.Business.Name)
		}
	})
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file must be reported, not silently replaced")
	}
}

func TestEmbeddedUIServes(t *testing.T) {
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := OpenStore(filepath.Join(t.TempDir(), "d.json"))
	rec := httptest.NewRecorder()
	NewServer(store, ui).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Agri-Input Licence Renewal Tracker") {
		t.Fatalf("index = %d", rec.Code)
	}
}

// A data file saved before FPA categories existed opens with its licence as
// saved, the state names it, and one call records the category.
func TestOldFPAFileOpensAndIsFlagged(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "dealer-data.json")
	old := `{"business":{"name":"","address":""},"tiers":[90,60,30,7],"seasons":[],"licences":[{"id":"a1","kind":"ph-fpa-fert","label":"","number":"FPA-1","premises":"","authority":"","region":"","issuedOn":"2026-01-10","expiresOn":"","noExpiry":false,"feeMinor":0,"filedOn":"","ticks":[0],"customItems":[],"sources":[],"docs":[],"history":[],"notes":""}]}`
	if err := os.WriteFile(data, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(data)
	if err != nil {
		t.Fatalf("old file must open: %v", err)
	}
	h := &harness{t: t, srv: NewServer(store, fstest.MapFS{"index.html": {Data: []byte("x")}}), dir: dir, data: data}
	h.srv.now = func() licence.Date { d, _ := licence.ParseDate("2026-05-01"); return d }

	var st stateResponse
	h.json("GET", "/api/state", nil, 200, &st)
	if len(st.Stale) != 1 || st.Stale[0].LicenceID != "a1" || len(st.Categories) != 4 {
		t.Fatalf("stale %+v categories %d", st.Stale, len(st.Categories))
	}
	if got := licence.Expiry(st.Licences[0]).String(); got != "2027-01-09" {
		t.Fatalf("the saved licence's term changed on load: %s", got)
	}
	var out struct {
		Licence licence.Licence `json:"licence"`
		Lost    []string        `json:"lost"`
	}
	h.json("POST", "/api/licence/category", map[string]string{"id": "a1", "category": "dealer"}, 200, &out)
	if got := licence.Expiry(out.Licence).String(); got != "2029-01-09" || len(out.Lost) != 1 {
		t.Fatalf("after choosing dealer: expiry %s, lost %v", got, out.Lost)
	}
	h.json("POST", "/api/licence/category", map[string]string{"id": "a1", "category": "bogus"}, 400, nil)
	h.json("GET", "/api/state", nil, 200, &st)
	if len(st.Stale) != 0 {
		t.Fatalf("notice should be gone: %+v", st.Stale)
	}
}
