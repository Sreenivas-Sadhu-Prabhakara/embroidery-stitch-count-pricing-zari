package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/embroidery-stitch-count-pricing-zari/internal/zari"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
//
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
//
// Weights and amounts cross this boundary as TEXT and are parsed once, here,
// into whole milligrams and whole paise. No number in a request body is ever a
// decimal: a browser's JSON would make it a binary float, and a binary float
// cannot hold a tenth of a gram of gold.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading what a unit pays its karigars.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/quote", s.handleQuote)
	s.mux.HandleFunc("GET /api/account", s.handleAccount)
	s.mux.HandleFunc("GET /api/slip", s.handleSlip)

	s.mux.HandleFunc("POST /api/entry", s.handleEntry)
	s.mux.HandleFunc("PUT /api/karigar", s.handlePutKarigar)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type basisInfo struct {
	Code      zari.Basis `json:"code"`
	Label     string     `json:"label"`
	RateUnit  string     `json:"rateUnit"`
	CountUnit string     `json:"countUnit"`
}

type stateResponse struct {
	Today     string                  `json:"today"`
	DataFile  string                  `json:"dataFile"`
	Unit      zari.Unit               `json:"unit"`
	Karigars  []zari.Karigar          `json:"karigars"`
	Defaults  []zari.AllowanceDefault `json:"allowanceDefaults"`
	Rates     []zari.MaterialRate     `json:"materialRates"`
	Materials []string                `json:"materials"`
	Bases     []basisInfo             `json:"bases"`
	Jobs      []zari.JobSummary       `json:"jobs"`
	Balances  []zari.MaterialBalance  `json:"balances"`
	Entries   []zari.Entry            `json:"entries"`
	Reversed  map[string]int          `json:"reversed"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:     s.now().Format("2006-01-02"),
		DataFile:  s.store.Path(),
		Karigars:  []zari.Karigar{},
		Defaults:  []zari.AllowanceDefault{},
		Rates:     []zari.MaterialRate{},
		Materials: []string{},
		Bases:     []basisInfo{},
		Entries:   []zari.Entry{},
		Reversed:  map[string]int{},
	}
	for _, basis := range zari.AllBases() {
		out.Bases = append(out.Bases, basisInfo{
			Code: basis, Label: basis.Label(), RateUnit: basis.RateUnit(), CountUnit: basis.CountUnit(),
		})
	}

	var err error
	s.store.Read(func(register *zari.Register) {
		out.Unit = register.Unit
		out.Karigars = append(out.Karigars, register.Karigars...)
		out.Defaults = append(out.Defaults, register.Defaults...)
		out.Rates = append(out.Rates, register.Rates...)
		out.Materials = append(out.Materials, register.Materials...)
		out.Entries = append(out.Entries, register.Entries...)
		for seq, by := range register.Reversed() {
			out.Reversed[strconv.Itoa(seq)] = by
		}
		if out.Jobs, err = register.Jobs(); err != nil {
			return
		}
		out.Balances, err = register.Balances()
	})
	if err != nil {
		// A register that cannot be totalled is reported, never shown as if it
		// could be.
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleQuote prices a job without writing anything, so a unit can quote a
// buyer before agreeing to the work.
func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	basis, err := zari.ParseBasis(strings.TrimSpace(query.Get("basis")))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rate, err := zari.ParsePaise(query.Get("rate"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	quantity, err := quantityFromQuery(query.Get("stitches"), query.Get("motifs"), query.Get("headMinutes"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	quote, err := zari.Price(basis, rate, quantity)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, quote)
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("karigar"))
	var account zari.Account
	var err error
	s.store.Read(func(register *zari.Register) { account, err = register.Account(code) })
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, account)
}

func (s *Server) handleSlip(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("karigar"))
	asOf := strings.TrimSpace(r.URL.Query().Get("asOf"))
	if asOf == "" {
		asOf = s.now().Format("2006-01-02")
	}
	var slip string
	var err error
	s.store.Read(func(register *zari.Register) { slip, err = register.Slip(code, asOf) })
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// The filename carries the karigar's code, never their name: a slip in a
	// downloads folder should not say who it is about.
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q",
			"slip-"+safeFilePart(code)+"-"+asOf+".txt"))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, slip)
}

// ---------- writes ----------

// entryRequest is one line as the interface sends it. Every weight and every
// amount is a string.
type entryRequest struct {
	Kind    string `json:"kind"`
	OnDate  string `json:"onDate"`
	Karigar string `json:"karigar"`
	JobID   string `json:"jobId"`
	Note    string `json:"note"`

	Design    string `json:"design"`
	Technique string `json:"technique"`
	Basis     string `json:"basis"`
	Rate      string `json:"rate"`

	Stitches    string `json:"stitches"`
	Motifs      string `json:"motifs"`
	HeadMinutes string `json:"headMinutes"`

	Material       string `json:"material"`
	Issued         string `json:"issued"`
	AllowanceKind  string `json:"allowanceKind"`
	Allowance      string `json:"allowance"`
	AllowanceBasis string `json:"allowanceBasis"`

	IssueSeq int    `json:"issueSeq"`
	Weighing string `json:"weighing"`
	Weight   string `json:"weight"`

	ShortfallRate string `json:"shortfallRate"`

	Amount string `json:"amount"`

	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
}

type entryResponse struct {
	Entry   zari.Entry   `json:"entry"`
	Account zari.Account `json:"account"`
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var in entryRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	entry, err := in.toEntry()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	var out entryResponse
	if err := s.store.Write(func(register *zari.Register) error {
		saved, err := register.Append(entry, s.now())
		if err != nil {
			return err
		}
		out.Entry = saved
		out.Account, err = register.Account(saved.KarigarCode)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// toEntry turns a request into a register line, parsing every weight and
// amount out of text. It checks the shape of the fields; the register itself
// checks whether the line may be written at all.
func (in entryRequest) toEntry() (zari.Entry, error) {
	entry := zari.Entry{
		Kind:        zari.Kind(strings.TrimSpace(in.Kind)),
		OnDate:      strings.TrimSpace(in.OnDate),
		KarigarCode: strings.TrimSpace(in.Karigar),
		JobID:       strings.TrimSpace(in.JobID),
		Note:        strings.TrimSpace(in.Note),
		Design:      strings.TrimSpace(in.Design),
		Technique:   strings.TrimSpace(in.Technique),
		Material:    strings.TrimSpace(in.Material),
		Supersedes:  in.Supersedes,
		Reason:      strings.TrimSpace(in.Reason),
		IssueSeq:    in.IssueSeq,
	}

	if basis := strings.TrimSpace(in.Basis); basis != "" {
		parsed, err := zari.ParseBasis(basis)
		if err != nil {
			return zari.Entry{}, err
		}
		entry.Basis = parsed
	}
	if weighing := strings.TrimSpace(in.Weighing); weighing != "" {
		switch zari.WeighKind(weighing) {
		case zari.WeighWork, zari.WeighWaste:
			entry.Weighing = zari.WeighKind(weighing)
		default:
			return zari.Entry{}, fmt.Errorf("%q is not a return weighing this tool records", weighing)
		}
	}
	if kind := strings.TrimSpace(in.AllowanceKind); kind != "" {
		switch zari.AllowanceKind(kind) {
		case zari.AllowancePercent, zari.AllowanceFlat:
			entry.AllowanceKind = zari.AllowanceKind(kind)
		default:
			return zari.Entry{}, fmt.Errorf("%q is not a way of setting a permissible wastage", kind)
		}
	}
	entry.AllowanceBasis = strings.TrimSpace(in.AllowanceBasis)

	var err error
	if entry.RatePaise, err = optionalPaise(in.Rate, "rate"); err != nil {
		return zari.Entry{}, err
	}
	if entry.AmountPaise, err = optionalPaise(in.Amount, "amount"); err != nil {
		return zari.Entry{}, err
	}
	if entry.ShortfallRatePerGram, err = optionalPaise(in.ShortfallRate, "rate per gram"); err != nil {
		return zari.Entry{}, err
	}
	if entry.IssuedMg, err = optionalGrams(in.Issued, "weight issued"); err != nil {
		return zari.Entry{}, err
	}
	if entry.WeightMg, err = optionalGrams(in.Weight, "weight"); err != nil {
		return zari.Entry{}, err
	}
	if entry.Quantity, err = quantityFromQuery(in.Stitches, in.Motifs, in.HeadMinutes); err != nil {
		return zari.Entry{}, err
	}

	switch entry.AllowanceKind {
	case zari.AllowancePercent:
		if entry.AllowanceBp, err = zari.ParsePercentBp(blankAsZero(in.Allowance)); err != nil {
			return zari.Entry{}, fmt.Errorf("permissible wastage: %w", err)
		}
	case zari.AllowanceFlat:
		if entry.AllowanceFlatMg, err = optionalGrams(in.Allowance, "permissible wastage"); err != nil {
			return zari.Entry{}, err
		}
	}
	return entry, nil
}

type karigarRequest struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Phone     string `json:"phone"`
	Technique string `json:"technique"`
	Note      string `json:"note"`
}

func (s *Server) handlePutKarigar(w http.ResponseWriter, r *http.Request) {
	var in karigarRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *zari.Register) error {
		return register.PutKarigar(zari.Karigar{
			Code: in.Code, Name: in.Name, Phone: in.Phone, Technique: in.Technique, Note: in.Note,
		})
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type defaultRequest struct {
	Technique string `json:"technique"`
	Material  string `json:"material"`
	Kind      string `json:"kind"`
	Allowance string `json:"allowance"`
	Basis     string `json:"basis"`
	SetOn     string `json:"setOn"`
}

type rateRequest struct {
	Material string `json:"material"`
	PerGram  string `json:"perGram"`
	Basis    string `json:"basis"`
	SetOn    string `json:"setOn"`
}

type settingsRequest struct {
	Unit     *zari.Unit        `json:"unit"`
	Defaults *[]defaultRequest `json:"allowanceDefaults"`
	Rates    *[]rateRequest    `json:"materialRates"`
}

// handlePutSettings changes the unit's name and the operator's own default
// figures.
//
// It cannot reach a single line of the register, and that is the point: a
// default changed today has no effect on an allowance already snapshotted onto
// an issue, so nobody's shortfall on work already done can move.
func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	defaults := []zari.AllowanceDefault{}
	if in.Defaults != nil {
		for _, d := range *in.Defaults {
			parsed, err := d.toDefault()
			if err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
			defaults = append(defaults, parsed)
		}
	}
	rates := []zari.MaterialRate{}
	if in.Rates != nil {
		for _, rate := range *in.Rates {
			parsed, err := rate.toRate()
			if err != nil {
				writeError(w, http.StatusBadRequest, err)
				return
			}
			rates = append(rates, parsed)
		}
	}

	if err := s.store.Write(func(register *zari.Register) error {
		if in.Unit != nil {
			register.Unit = zari.Unit{
				Name:  strings.TrimSpace(in.Unit.Name),
				Place: strings.TrimSpace(in.Unit.Place),
			}
		}
		if in.Defaults != nil {
			register.Defaults = defaults
		}
		if in.Rates != nil {
			register.Rates = rates
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (d defaultRequest) toDefault() (zari.AllowanceDefault, error) {
	out := zari.AllowanceDefault{
		Technique: strings.TrimSpace(d.Technique),
		Material:  strings.TrimSpace(d.Material),
		Basis:     strings.TrimSpace(d.Basis),
		SetOn:     strings.TrimSpace(d.SetOn),
	}
	if out.Material == "" {
		return out, fmt.Errorf("a default permissible wastage needs the material it applies to")
	}
	// The same discipline as an issue: a figure that is going to come out of
	// somebody's wages has to say where it came from.
	if out.Basis == "" {
		return out, fmt.Errorf("say where the %s permissible wastage comes from and when it was set", out.Material)
	}
	switch zari.AllowanceKind(strings.TrimSpace(d.Kind)) {
	case zari.AllowancePercent:
		bp, err := zari.ParsePercentBp(blankAsZero(d.Allowance))
		if err != nil {
			return out, err
		}
		out.Kind, out.Bp = zari.AllowancePercent, bp
	case zari.AllowanceFlat:
		flat, err := optionalGrams(d.Allowance, "permissible wastage")
		if err != nil {
			return out, err
		}
		out.Kind, out.FlatMg = zari.AllowanceFlat, flat
	default:
		return out, fmt.Errorf("say whether the %s permissible wastage is a percentage or a flat weight", out.Material)
	}
	return out, nil
}

func (rate rateRequest) toRate() (zari.MaterialRate, error) {
	out := zari.MaterialRate{
		Material: strings.TrimSpace(rate.Material),
		Basis:    strings.TrimSpace(rate.Basis),
		SetOn:    strings.TrimSpace(rate.SetOn),
	}
	if out.Material == "" {
		return out, fmt.Errorf("a rate needs the material it is a rate for")
	}
	if out.Basis == "" {
		return out, fmt.Errorf("say where the %s rate comes from and when it was set", out.Material)
	}
	perGram, err := zari.ParsePaise(blankAsZero(rate.PerGram))
	if err != nil {
		return out, err
	}
	if perGram < 0 {
		return out, fmt.Errorf("a rate per gram cannot be negative")
	}
	out.PaisePerGram = perGram
	return out, nil
}

// ---------- plumbing ----------

func quantityFromQuery(stitches, motifs, headMinutes string) (zari.Quantity, error) {
	out := zari.Quantity{}
	var err error
	if out.Stitches, err = optionalCount(stitches, "stitch count"); err != nil {
		return zari.Quantity{}, err
	}
	if out.Motifs, err = optionalCount(motifs, "motif count"); err != nil {
		return zari.Quantity{}, err
	}
	if out.HeadMinutes, err = optionalCount(headMinutes, "head-minutes"); err != nil {
		return zari.Quantity{}, err
	}
	return out, nil
}

func optionalCount(text, what string) (int64, error) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(text, ",", ""))
	if trimmed == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a whole number", what, strings.TrimSpace(text))
	}
	return parsed, nil
}

func optionalPaise(text, what string) (zari.Paise, error) {
	if strings.TrimSpace(text) == "" {
		return 0, nil
	}
	amount, err := zari.ParsePaise(text)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	return amount, nil
}

func optionalGrams(text, what string) (zari.Milligrams, error) {
	if strings.TrimSpace(text) == "" {
		return 0, nil
	}
	weight, err := zari.ParseGrams(text)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", what, err)
	}
	return weight, nil
}

func blankAsZero(text string) string {
	if strings.TrimSpace(text) == "" {
		return "0"
	}
	return text
}

// safeFilePart keeps a karigar's code out of trouble in a filename and keeps
// anything else out of the filename entirely.
func safeFilePart(text string) string {
	var b strings.Builder
	for _, r := range text {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "karigar"
	}
	return b.String()
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
