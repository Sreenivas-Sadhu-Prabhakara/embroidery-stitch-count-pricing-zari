package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/embroidery-stitch-count-pricing-zari/internal/zari"
)

var apiNow = time.Date(2026, 5, 20, 10, 0, 0, 0, time.UTC)

func testServer(t *testing.T) *Server {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	var ui fs.FS = fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html>")}}
	server := NewServer(store, ui)
	server.now = func() time.Time { return apiNow }
	return server
}

func do(t *testing.T, server *Server, method, path string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encoding the request: %v", err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, request)

	payload := map[string]any{}
	if strings.HasPrefix(recorder.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decoding %s %s: %v (%s)", method, path, err, recorder.Body.String())
		}
	}
	return recorder, payload
}

func post(t *testing.T, server *Server, body map[string]any) map[string]any {
	t.Helper()
	recorder, payload := do(t, server, "POST", "/api/entry", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("POST /api/entry %v: %d %s", body["kind"], recorder.Code, recorder.Body.String())
	}
	return payload
}

func seedKarigar(t *testing.T, server *Server) {
	t.Helper()
	recorder, _ := do(t, server, "PUT", "/api/karigar", map[string]any{
		"code": "KR-1", "name": "Rafiq Ansari", "technique": "zardozi",
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/karigar: %d %s", recorder.Code, recorder.Body.String())
	}
}

// TestTheApiRefusesToDeductFromAMissingWeighing is the behaviour this tool
// exists for, checked at the boundary the interface actually uses.
func TestTheApiRefusesToDeductFromAMissingWeighing(t *testing.T) {
	server := testServer(t)
	seedKarigar(t, server)

	post(t, server, map[string]any{"kind": "job", "karigar": "KR-1", "onDate": "2026-05-01",
		"jobId": "JOB-7", "design": "dupatta border", "basis": "stitch-1000", "rate": "120.00"})
	issue := post(t, server, map[string]any{"kind": "issue", "karigar": "KR-1", "onDate": "2026-05-01",
		"jobId": "JOB-7", "material": "gold zari", "issued": "12.000",
		"allowanceKind": "percent", "allowance": "2", "allowanceBasis": "unit norm, set 2026-04-01"})
	issueSeq := int(issue["entry"].(map[string]any)["seq"].(float64))

	post(t, server, map[string]any{"kind": "work", "karigar": "KR-1", "onDate": "2026-05-04",
		"jobId": "JOB-7", "stitches": "48000"})
	post(t, server, map[string]any{"kind": "close", "karigar": "KR-1", "onDate": "2026-05-06",
		"issueSeq": issueSeq})
	post(t, server, map[string]any{"kind": "weighing", "karigar": "KR-1", "onDate": "2026-05-06",
		"issueSeq": issueSeq, "weighing": "work", "weight": "9.200"})

	// The waste has not been weighed. The deduction must be refused, loudly.
	recorder, payload := do(t, server, "POST", "/api/entry", map[string]any{
		"kind": "deduction", "karigar": "KR-1", "onDate": "2026-05-07",
		"issueSeq": issueSeq, "shortfallRate": "4.20"})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("a deduction from a missing weighing returned %d", recorder.Code)
	}
	message, _ := payload["error"].(string)
	for _, want := range []string{"weighing is missing", "waste", "NOT been weighed"} {
		if !strings.Contains(message, want) {
			t.Errorf("the refusal does not mention %q: %s", want, message)
		}
	}

	// Nothing was deducted, and the account says why it is not final.
	recorder, account := do(t, server, "GET", "/api/account?karigar=KR-1", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/account: %d", recorder.Code)
	}
	if account["deductedPaise"].(float64) != 0 {
		t.Errorf("deducted %v from an unknown shortfall", account["deductedPaise"])
	}
	if account["netPayablePaise"].(float64) != account["earnedPaise"].(float64) {
		t.Errorf("net payable %v is not the %v earned", account["netPayablePaise"], account["earnedPaise"])
	}
	if pending, _ := account["pending"].([]any); len(pending) == 0 {
		t.Error("the account reads as settled with a weighing missing")
	}

	// The un-weighed issue is at the top of the board, not the bottom.
	recorder, state := do(t, server, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/state: %d", recorder.Code)
	}
	balances, _ := state["balances"].([]any)
	if len(balances) == 0 {
		t.Fatal("no balances on the board")
	}
	first := balances[0].(map[string]any)
	if first["shortfallKnown"].(bool) {
		t.Error("a settled issue sorts above an un-weighed one")
	}
	if first["shortfallMg"].(float64) != 0 {
		t.Errorf("an unknown shortfall was published as %v mg", first["shortfallMg"])
	}

	// And the slip says it in words, where the figure would have been.
	recorder, _ = do(t, server, "GET", "/api/slip?karigar=KR-1", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/slip: %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/plain") {
		t.Errorf("the slip came back as %q", got)
	}
	for _, want := range []string{"NOT WEIGHED", "NOT COMPUTED", "THIS SLIP IS NOT FINAL"} {
		if !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("the slip does not say %q", want)
		}
	}

	// Weigh the waste — even at nought — and it computes.
	post(t, server, map[string]any{"kind": "weighing", "karigar": "KR-1", "onDate": "2026-05-06",
		"issueSeq": issueSeq, "weighing": "waste", "weight": "1.500"})
	result := post(t, server, map[string]any{"kind": "deduction", "karigar": "KR-1", "onDate": "2026-05-07",
		"issueSeq": issueSeq, "shortfallRate": "4.20"})
	entry := result["entry"].(map[string]any)
	if entry["shortfallMg"].(float64) != 1060 {
		t.Errorf("shortfall %v mg, want 1060", entry["shortfallMg"])
	}
	if entry["amountPaise"].(float64) != 445 {
		t.Errorf("deduction %v paise, want 445", entry["amountPaise"])
	}
}

// TestChangingADefaultLeavesExistingIssuesAlone drives the snapshot promise
// through the API: the settings endpoint cannot reach an issue already made.
func TestChangingADefaultLeavesExistingIssuesAlone(t *testing.T) {
	server := testServer(t)
	seedKarigar(t, server)
	post(t, server, map[string]any{"kind": "job", "karigar": "KR-1", "onDate": "2026-05-01",
		"jobId": "JOB-7", "basis": "motif", "rate": "25.00"})
	issue := post(t, server, map[string]any{"kind": "issue", "karigar": "KR-1", "onDate": "2026-05-01",
		"jobId": "JOB-7", "material": "gold zari", "issued": "12.000",
		"allowanceKind": "percent", "allowance": "2", "allowanceBasis": "panel norm, set 2026-04-01"})
	issueSeq := int(issue["entry"].(map[string]any)["seq"].(float64))
	post(t, server, map[string]any{"kind": "close", "karigar": "KR-1", "onDate": "2026-05-06",
		"issueSeq": issueSeq})
	post(t, server, map[string]any{"kind": "weighing", "karigar": "KR-1", "onDate": "2026-05-06",
		"issueSeq": issueSeq, "weighing": "work", "weight": "9.200"})
	post(t, server, map[string]any{"kind": "weighing", "karigar": "KR-1", "onDate": "2026-05-06",
		"issueSeq": issueSeq, "weighing": "waste", "weight": "1.500"})

	before := balanceFor(t, server, issueSeq)

	recorder, payload := do(t, server, "PUT", "/api/settings", map[string]any{
		"allowanceDefaults": []map[string]any{{
			"technique": "zardozi", "material": "gold zari", "kind": "percent",
			"allowance": "0.5", "basis": "tightened after a buyer audit", "setOn": "2026-05-18",
		}},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings: %d %s", recorder.Code, recorder.Body.String())
	}
	if defaults, _ := payload["allowanceDefaults"].([]any); len(defaults) != 1 {
		t.Fatalf("the default was not saved: %v", payload["allowanceDefaults"])
	}

	after := balanceFor(t, server, issueSeq)
	if after["allowanceAppliedMg"] != before["allowanceAppliedMg"] || after["shortfallMg"] != before["shortfallMg"] {
		t.Fatalf("changing the default moved an existing issue: %v/%v -> %v/%v",
			before["allowanceAppliedMg"], before["shortfallMg"],
			after["allowanceAppliedMg"], after["shortfallMg"])
	}
	if after["shortfallMg"].(float64) != 1060 {
		t.Fatalf("shortfall %v mg, want 1060 from the snapshot", after["shortfallMg"])
	}

	// A default with no stated source is refused, like an issue with none.
	recorder, _ = do(t, server, "PUT", "/api/settings", map[string]any{
		"allowanceDefaults": []map[string]any{{
			"material": "gold zari", "kind": "percent", "allowance": "1",
		}},
	})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("a default with no basis returned %d", recorder.Code)
	}
}

func balanceFor(t *testing.T, server *Server, issueSeq int) map[string]any {
	t.Helper()
	recorder, state := do(t, server, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/state: %d", recorder.Code)
	}
	for _, raw := range state["balances"].([]any) {
		balance := raw.(map[string]any)
		if int(balance["issueSeq"].(float64)) == issueSeq {
			return balance
		}
	}
	t.Fatalf("issue %d is not on the board", issueSeq)
	return nil
}

func TestQuotePricesEachBasisAndRefusesAMixedOne(t *testing.T) {
	server := testServer(t)
	cases := []struct {
		query string
		want  float64
	}{
		{"basis=stitch-1000&rate=120.00&stitches=48000", 576000},
		{"basis=motif&rate=120.00&motifs=36", 432000},
		{"basis=head-hour&rate=120.00&headMinutes=540", 108000},
	}
	for _, tc := range cases {
		recorder, payload := do(t, server, "GET", "/api/quote?"+tc.query, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET /api/quote?%s: %d %s", tc.query, recorder.Code, recorder.Body.String())
		}
		if payload["amountPaise"].(float64) != tc.want {
			t.Errorf("%s gave %v paise, want %v", tc.query, payload["amountPaise"], tc.want)
		}
		if payload["basisLabel"] == "" || payload["working"] == "" {
			t.Errorf("%s came back with no basis or working: %v", tc.query, payload)
		}
	}

	recorder, payload := do(t, server, "GET", "/api/quote?basis=motif&rate=120.00&motifs=36&stitches=48000", nil)
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("a mixed quantity returned %d", recorder.Code)
	}
	if !strings.Contains(payload["error"].(string), "priced per motif") {
		t.Errorf("the refusal does not name the basis: %v", payload["error"])
	}
}

// TestTheApiRefusesLabelTextAsAValue — a select element with no explicit value
// submits its own label, so every choice is checked at the server.
func TestTheApiRefusesLabelTextAsAValue(t *testing.T) {
	server := testServer(t)
	seedKarigar(t, server)
	bad := []map[string]any{
		{"kind": "job", "karigar": "KR-1", "onDate": "2026-05-01", "jobId": "J1",
			"basis": "per motif", "rate": "25.00"},
		{"kind": "job", "karigar": "KR-1", "onDate": "2026-05-01", "jobId": "J1",
			"basis": "— choose a basis —", "rate": "25.00"},
		{"kind": "issue", "karigar": "KR-1", "onDate": "2026-05-01", "jobId": "J1",
			"material": "gold zari", "issued": "1", "allowanceKind": "percentage",
			"allowance": "2", "allowanceBasis": "x"},
		{"kind": "weighing", "karigar": "KR-1", "onDate": "2026-05-01", "issueSeq": 1,
			"weighing": "returned as work", "weight": "1"},
		{"kind": "— choose —", "karigar": "KR-1", "onDate": "2026-05-01"},
	}
	for _, body := range bad {
		recorder, _ := do(t, server, "POST", "/api/entry", body)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("%v was accepted with %d", body, recorder.Code)
		}
	}
	// A field this tool does not know is refused rather than ignored.
	recorder, _ := do(t, server, "POST", "/api/entry", map[string]any{
		"kind": "advance", "karigar": "KR-1", "onDate": "2026-05-01",
		"amount": "100.00", "surprise": "yes"})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown field was accepted with %d", recorder.Code)
	}
}

func TestAmountsAndWeightsCrossTheApiAsText(t *testing.T) {
	server := testServer(t)
	seedKarigar(t, server)
	// A JSON number where a weight belongs is refused, because a browser's
	// JSON number is a binary float and a tenth of a gram of gold is money.
	recorder, _ := do(t, server, "POST", "/api/entry", map[string]any{
		"kind": "advance", "karigar": "KR-1", "onDate": "2026-05-01", "amount": 100.0})
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("a floating-point amount was accepted with %d", recorder.Code)
	}
	result := post(t, server, map[string]any{
		"kind": "advance", "karigar": "KR-1", "onDate": "2026-05-01", "amount": "1,250.50"})
	if got := result["entry"].(map[string]any)["amountPaise"].(float64); got != 125050 {
		t.Errorf("1,250.50 became %v paise", got)
	}
}

func TestStateStartsEmptyAndSeedsNothing(t *testing.T) {
	server := testServer(t)
	recorder, state := do(t, server, "GET", "/api/state", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/state: %d", recorder.Code)
	}
	for _, key := range []string{"karigars", "allowanceDefaults", "materialRates", "materials", "jobs", "balances", "entries"} {
		list, ok := state[key].([]any)
		if !ok {
			t.Fatalf("%s came back as %T, want a list", key, state[key])
		}
		if len(list) != 0 {
			t.Errorf("%s is seeded with %d entries; this tool ships no trade norms", key, len(list))
		}
	}
	if bases, _ := state["bases"].([]any); len(bases) != 3 {
		t.Errorf("the three pricing bases are not offered: %v", state["bases"])
	}
	if state["today"] != "2026-05-20" {
		t.Errorf("today is %v", state["today"])
	}
}

func TestUnknownKarigarIsNotFound(t *testing.T) {
	server := testServer(t)
	for _, path := range []string{"/api/account?karigar=NOBODY", "/api/slip?karigar=NOBODY"} {
		recorder, _ := do(t, server, "GET", path, nil)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s returned %d, want 404", path, recorder.Code)
		}
	}
}

func TestSlipDownloadNamesNoKarigar(t *testing.T) {
	server := testServer(t)
	seedKarigar(t, server)
	recorder, _ := do(t, server, "GET", "/api/slip?karigar=KR-1&download=1", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET /api/slip: %d", recorder.Code)
	}
	disposition := recorder.Header().Get("Content-Disposition")
	if !strings.Contains(disposition, "slip-KR-1-") {
		t.Errorf("the filename is %q", disposition)
	}
	if strings.Contains(strings.ToLower(disposition), "rafiq") {
		t.Errorf("the filename carries the karigar's name: %q", disposition)
	}
}

func TestEntryIsPersistedAndReplayable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	var ui fs.FS = fstest.MapFS{}
	server := NewServer(store, ui)
	server.now = func() time.Time { return apiNow }
	seedKarigar(t, server)
	post(t, server, map[string]any{"kind": "job", "karigar": "KR-1", "onDate": "2026-05-01",
		"jobId": "JOB-7", "basis": "head-hour", "rate": "300.00"})
	post(t, server, map[string]any{"kind": "work", "karigar": "KR-1", "onDate": "2026-05-04",
		"jobId": "JOB-7", "headMinutes": "540"})

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	var account zari.Account
	reopened.Read(func(register *zari.Register) {
		account, err = register.Account("KR-1")
	})
	if err != nil {
		t.Fatalf("account after reopening: %v", err)
	}
	if account.EarnedPaise != 270_000 {
		t.Errorf("540 head-minutes at 300.00 a head-hour earned %s, want 2700.00", zari.FormatPaise(account.EarnedPaise))
	}
}
