package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/agri-input-licence-renewal-tracker/internal/licence"
)

const (
	maxBodyBytes = 1 << 20  // JSON edits
	maxDocBytes  = 10 << 20 // one scanned document
)

// allowedDocs maps the content type sniffed from a scan's own bytes — never
// the name or the header the browser sent — to the extension it is stored as.
var allowedDocs = map[string]string{
	"application/pdf": "pdf",
	"image/jpeg":      "jpg",
	"image/png":       "png",
	"image/webp":      "webp",
}

// Server is the local web interface and its JSON API over one Store. Everything
// is same-origin on the loopback address; nothing is fetched from anywhere.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() licence.Date
}

func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: licence.Today}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/reminders.ics", s.handleICS)
	s.mux.HandleFunc("GET /api/pack.zip", s.handlePack)
	s.mux.HandleFunc("GET /api/doc", s.handleGetDoc)
	s.mux.HandleFunc("PUT /api/licence", s.handlePutLicence)
	s.mux.HandleFunc("DELETE /api/licence", s.handleDeleteLicence)
	s.mux.HandleFunc("POST /api/renew", s.handleRenew)
	s.mux.HandleFunc("PUT /api/tick", s.handleTick)
	s.mux.HandleFunc("POST /api/licence/category", s.handleCategory)
	s.mux.HandleFunc("POST /api/doc", s.handleUploadDoc)
	s.mux.HandleFunc("DELETE /api/doc", s.handleDeleteDoc)
	s.mux.HandleFunc("PUT /api/settings", s.handleSettings)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	// A page on another site can still fire a "simple" request at a loopback
	// port. Refuse any change that a browser says came from another origin.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if origin := r.Header.Get("Origin"); origin != "" {
			if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
				writeError(w, http.StatusForbidden, errors.New("changes are only accepted from this tool's own page"))
				return
			}
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeError(w, http.StatusForbidden, errors.New("changes are only accepted from this tool's own page"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type stateResponse struct {
	Today    licence.Date     `json:"today"`
	DataFile string           `json:"dataFile"`
	DocsDir  string           `json:"docsDir"`
	Business licence.Business `json:"business"`
	Tiers    []int            `json:"tiers"`
	Seasons  []licence.Season `json:"seasons"`
	Presets  []licence.Preset `json:"presets"`
	// Categories are the FPA licence categories; Stale names FPA licences
	// saved before categories existed.
	Categories []licence.FPACategory   `json:"categories"`
	Stale      []licence.LicenceNotice `json:"stale"`
	Licences   []licence.Licence       `json:"licences"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: s.now(), DataFile: s.store.Path(), DocsDir: s.store.DocsDir(), Presets: licence.Presets(), Categories: licence.FPACategories()}
	s.store.Read(func(reg *licence.Register) {
		out.Business, out.Tiers, out.Seasons = reg.Business, reg.Tiers, reg.Seasons
		out.Stale = reg.StaleLicences()
		out.Licences = append([]licence.Licence{}, reg.Licences...)
	})
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf     licence.Date       `json:"asOf"`
	Rows     []licence.Row      `json:"rows"`
	Counts   licence.Counts     `json:"counts"`
	Upcoming []licence.Reminder `json:"upcoming"`
	Fees     []licence.FeeTotal `json:"fees"`
	Horizon  int                `json:"horizon"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	horizon, err := intParam(r, "days", 120, 1, 730)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := boardResponse{AsOf: asOf, Horizon: horizon}
	s.store.Read(func(reg *licence.Register) {
		out.Rows = reg.Board(asOf)
		out.Upcoming = reg.Upcoming(asOf, horizon)
		out.Fees = reg.FeesDue(asOf, horizon)
	})
	out.Counts = licence.Summarise(out.Rows)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleICS(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	days, err := intParam(r, "days", 400, 1, 1500)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var rems []licence.Reminder
	var business string
	s.store.Read(func(reg *licence.Register) {
		rems = reg.Upcoming(asOf, days)
		business = reg.Business.Name
	})
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="licence-reminders.ics"`)
	_ = licence.WriteICS(w, business, rems, time.Now())
}

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	asOf, err := s.asOf(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := r.URL.Query().Get("id")
	var row licence.Row
	var business licence.Business
	found := false
	s.store.Read(func(reg *licence.Register) {
		l, ok := reg.Find(id)
		if ok {
			found, row, business = true, reg.Evaluate(l, asOf), reg.Business
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no licence %q is on the register", id))
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="renewal-pack-%s.zip"`, row.Licence.Kind))
	// Headers are gone once the zip starts; a failure part-way can only stop.
	_ = licence.WritePack(w, business, row, asOf, func(d licence.Doc) (io.ReadCloser, error) {
		return s.store.OpenDoc(d.File)
	})
}

func (s *Server) handleGetDoc(w http.ResponseWriter, r *http.Request) {
	doc, err := s.findDoc(r)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	f, err := s.store.OpenDoc(doc.File)
	if err != nil {
		writeError(w, http.StatusNotFound, fmt.Errorf("the scan for %q is missing from the docs folder", doc.Name))
		return
	}
	defer f.Close()
	ext := doc.File[strings.LastIndexByte(doc.File, '.')+1:]
	for ctype, e := range allowedDocs {
		if e == ext {
			w.Header().Set("Content-Type", ctype)
		}
	}
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(doc.Name))
	_, _ = io.Copy(w, f)
}

func (s *Server) findDoc(r *http.Request) (licence.Doc, error) {
	q := r.URL.Query()
	var out licence.Doc
	err := fmt.Errorf("no document %q on licence %q", q.Get("doc"), q.Get("id"))
	s.store.Read(func(reg *licence.Register) {
		l, ok := reg.Find(q.Get("id"))
		if !ok {
			return
		}
		for _, d := range l.Docs {
			if d.ID == q.Get("doc") {
				out, err = d, nil
			}
		}
	})
	return out, err
}

// ---------- writes ----------

// licenceRequest is a licence as the form sends it, with the fee as typed
// ("1,250.50") so it is turned into minor units here and nowhere else.
type licenceRequest struct {
	licence.Licence
	Fee *string `json:"fee"`
}

func (s *Server) handlePutLicence(w http.ResponseWriter, r *http.Request) {
	var in licenceRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.Fee != nil {
		minor, err := licence.ParseMinor(*in.Fee)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("renewal fee: %w", err))
			return
		}
		in.FeeMinor = minor
	}
	var saved licence.Licence
	if err := s.store.Write(func(reg *licence.Register) error {
		var err error
		saved, err = reg.Put(in.Licence)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteLicence(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	var gone licence.Licence
	if err := s.store.Write(func(reg *licence.Register) error {
		var ok bool
		if gone, ok = reg.Remove(id); !ok {
			return fmt.Errorf("no licence %q is on the register", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	for _, d := range gone.Docs {
		_ = s.store.DeleteDoc(d.File) // the register no longer points at it either way
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type renewRequest struct {
	ID        string       `json:"id"`
	Number    string       `json:"number"`
	IssuedOn  licence.Date `json:"issuedOn"`
	ExpiresOn licence.Date `json:"expiresOn"`
}

func (s *Server) handleRenew(w http.ResponseWriter, r *http.Request) {
	var in renewRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licence.Licence
	if err := s.store.Write(func(reg *licence.Register) error {
		var err error
		saved, err = reg.Renew(in.ID, in.Number, in.IssuedOn, in.ExpiresOn, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type tickRequest struct {
	ID   string `json:"id"`
	Item int    `json:"item"`
	Done bool   `json:"done"`
}

func (s *Server) handleTick(w http.ResponseWriter, r *http.Request) {
	var in tickRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licence.Licence
	if err := s.store.Write(func(reg *licence.Register) error {
		var err error
		saved, err = reg.SetTick(in.ID, in.Item, in.Done)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// handleCategory answers the notice on an FPA licence saved without a
// category, and names what of its checklist could not be carried over.
func (s *Server) handleCategory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID       string `json:"id"`
		Category string `json:"category"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out struct {
		Licence licence.Licence `json:"licence"`
		Lost    []string        `json:"lost"`
	}
	if err := s.store.Write(func(reg *licence.Register) error {
		var err error
		out.Licence, out.Lost, err = reg.SetCategory(in.ID, in.Category)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if out.Lost == nil {
		out.Lost = []string{}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleUploadDoc takes the raw bytes of one scan as the request body, with the
// licence, checklist line and original file name in the query.
func (s *Server) handleUploadDoc(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	item, err := intParam(r, "item", -1, -1, 1000)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	name := strings.TrimSpace(q.Get("name"))
	if name == "" || len([]rune(name)) > 120 {
		writeError(w, http.StatusBadRequest, errors.New("give the document a file name of up to 120 characters"))
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxDocBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("a scan can be at most 10 MB — scan at a lower resolution or save as PDF"))
		return
	}
	if len(raw) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("the file is empty"))
		return
	}
	ext, ok := allowedDocs[http.DetectContentType(raw)]
	if !ok {
		writeError(w, http.StatusUnsupportedMediaType, errors.New("only PDF, JPEG, PNG or WebP scans can be stored"))
		return
	}
	file, err := s.store.SaveDoc(raw, ext)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	doc := licence.Doc{ID: newDocID(), Name: name, File: file, Item: item, Size: int64(len(raw)), SHA256: sha256Hex(raw), AddedOn: s.now()}
	var saved licence.Licence
	if err := s.store.Write(func(reg *licence.Register) error {
		var err error
		saved, err = reg.AddDoc(q.Get("id"), doc)
		return err
	}); err != nil {
		_ = s.store.DeleteDoc(file) // nothing refers to it
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteDoc(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var gone licence.Doc
	if err := s.store.Write(func(reg *licence.Register) error {
		var err error
		gone, err = reg.RemoveDoc(q.Get("id"), q.Get("doc"))
		return err
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if err := s.store.DeleteDoc(gone.File); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Errorf("removed from the register, but the file could not be deleted: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": gone.ID})
}

type settingsRequest struct {
	Business *licence.Business `json:"business"`
	Tiers    []int             `json:"tiers"`
	Seasons  []licence.Season  `json:"seasons"`
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *licence.Register) error {
		if in.Business != nil {
			name, addr := strings.TrimSpace(in.Business.Name), strings.TrimSpace(in.Business.Address)
			if len([]rune(name)) > 120 || len([]rune(addr)) > 300 {
				return errors.New("the business name or address is too long")
			}
			reg.Business = licence.Business{Name: name, Address: addr}
		}
		if in.Tiers != nil {
			if err := licence.ValidateTiers(in.Tiers); err != nil {
				return err
			}
			reg.Tiers = in.Tiers
		}
		if in.Seasons != nil {
			if err := licence.ValidateSeasons(in.Seasons); err != nil {
				return err
			}
			reg.Seasons = in.Seasons
		}
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func (s *Server) asOf(r *http.Request) (licence.Date, error) {
	d, err := licence.ParseDate(r.URL.Query().Get("asOf"))
	if err != nil || !d.IsZero() {
		return d, err
	}
	return s.now(), nil
}

func intParam(r *http.Request, key string, def, lo, hi int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", key, lo, hi)
	}
	return n, nil
}

func decodeBody(r *http.Request, target any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func newDocID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // crypto/rand does not fail on supported platforms
	return hex.EncodeToString(b)
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
