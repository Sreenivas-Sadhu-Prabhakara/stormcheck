package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
)

func newTestServer(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	return NewServer(store), store
}

func do(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, path, nil)
	} else {
		var raw []byte
		switch b := body.(type) {
		case string:
			raw = []byte(b)
		default:
			var err error
			raw, err = json.Marshal(b)
			if err != nil {
				t.Fatalf("marshal the request: %v", err)
			}
		}
		r = httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder, dst any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), dst); err != nil {
		t.Fatalf("the response is not JSON (%d): %s", w.Code, w.Body.String())
	}
}

func fieldErrors(t *testing.T, w *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var body struct {
		Errors map[string]string `json:"errors"`
	}
	decode(t, w, &body)
	return body.Errors
}

func TestHealth(t *testing.T) {
	h, _ := newTestServer(t)
	w := do(t, h, http.MethodGet, "/api/health", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

// Every failure under /api/ is JSON, including the two the router produces
// before any handler runs. A client that parses every response as JSON must not
// be handed "404 page not found".
func TestRouterFailuresAreJSON(t *testing.T) {
	h, _ := newTestServer(t)

	w := do(t, h, http.MethodGet, "/api/nothing-here", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", w.Code)
	}
	if got := fieldErrors(t, w)["request"]; got == "" {
		t.Errorf("the 404 body is %q", w.Body.String())
	}

	w = do(t, h, http.MethodDelete, "/api/rules", nil)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status %d, want 405", w.Code)
	}
	if got := fieldErrors(t, w)["request"]; got == "" {
		t.Errorf("the 405 body is %q", w.Body.String())
	}
}

func TestListRules(t *testing.T) {
	h, store := newTestServer(t)

	w := do(t, h, http.MethodGet, "/api/rules", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Rules []ruleDTO `json:"rules"`
	}
	decode(t, w, &body)
	if len(body.Rules) != len(domain.AllRuleCodes()) {
		t.Fatalf("got %d rule(s), want %d", len(body.Rules), len(domain.AllRuleCodes()))
	}
	for _, r := range body.Rules {
		// A screen that shows a shipped row has to be able to say whether it is
		// still the shipped wording, so provenance is on the wire.
		if r.Source != string(domain.SourceSeed) || !r.IsDefault {
			t.Errorf("%s came back as %q (default %v)", r.Code, r.Source, r.IsDefault)
		}
		if r.LeavesOpen == "" {
			t.Errorf("%s came back with nothing under leavesOpen", r.Code)
		}
		if r.TierLabel == "" {
			t.Errorf("%s came back with no tier label", r.Code)
		}
	}

	// Retired rules are out unless they are asked for.
	if _, err := store.SetRuleActive(t.Context(), 1, domain.RuleNoJitter, false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	w = do(t, h, http.MethodGet, "/api/rules", nil)
	decode(t, w, &body)
	for _, r := range body.Rules {
		if r.Code == domain.RuleNoJitter {
			t.Error("a retired rule came back without includeRetired")
		}
	}
	w = do(t, h, http.MethodGet, "/api/rules?includeRetired=true", nil)
	decode(t, w, &body)
	found := false
	for _, r := range body.Rules {
		if r.Code == domain.RuleNoJitter {
			found = true
			if r.Active {
				t.Error("a retired rule came back as active")
			}
			if r.IsDefault {
				t.Error("a rule somebody retired still reads as a shipped default")
			}
		}
	}
	if !found {
		t.Error("includeRetired=true did not return the retired rule")
	}
}

func TestUpdateRule(t *testing.T) {
	h, _ := newTestServer(t)

	w := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleNoJitter, map[string]any{
		"title": "Our own wording", "tier": 2,
		"rationale": "because we say so", "leavesOpen": "quite a lot",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var rule ruleDTO
	decode(t, w, &rule)
	if rule.Title != "Our own wording" || rule.Tier != 2 {
		t.Errorf("the edit did not take: %+v", rule)
	}
	if rule.Source != string(domain.SourceUser) || rule.IsDefault {
		t.Errorf("an edited rule still reads as a shipped default: %+v", rule)
	}
}

func TestUpdateRule_BadInputIsRejectedByField(t *testing.T) {
	h, _ := newTestServer(t)

	tests := []struct {
		name  string
		body  any
		field string
	}{
		{"a missing field", map[string]any{"title": "x", "tier": 1, "rationale": "y"}, "leavesOpen"},
		{"a tier outside the scale",
			map[string]any{"title": "x", "tier": 9, "rationale": "y", "leavesOpen": "z"}, "tier"},
		{"an empty title",
			map[string]any{"title": "", "tier": 1, "rationale": "y", "leavesOpen": "z"}, "title"},
		{"nothing left open",
			map[string]any{"title": "x", "tier": 1, "rationale": "y", "leavesOpen": ""}, "leavesOpen"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleNoJitter, tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d, want 400: %s", w.Code, w.Body.String())
			}
			if _, named := fieldErrors(t, w)[tc.field]; !named {
				t.Errorf("the rejection is %v, and does not name %q", fieldErrors(t, w), tc.field)
			}
		})
	}
}

// A misspelled field is reported, never ignored. A client sending "attemps"
// should be told so, not handed a report built on something it did not ask for.
func TestUnknownFieldsAreRejected(t *testing.T) {
	h, _ := newTestServer(t)
	w := do(t, h, http.MethodPut, "/api/rules/"+domain.RuleNoJitter,
		`{"title":"x","tier":1,"rationale":"y","leavesOpen":"z","colour":"blue"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", w.Code, w.Body.String())
	}
	if _, named := fieldErrors(t, w)["body"]; !named {
		t.Errorf("the rejection is %v", fieldErrors(t, w))
	}
}

func TestUpdateRule_NotFound(t *testing.T) {
	h, _ := newTestServer(t)
	w := do(t, h, http.MethodPut, "/api/rules/SC-NOT-A-RULE", map[string]any{
		"title": "x", "tier": 1, "rationale": "y", "leavesOpen": "z",
	})
	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404: %s", w.Code, w.Body.String())
	}
}

func TestSettings(t *testing.T) {
	h, _ := newTestServer(t)

	w := do(t, h, http.MethodGet, "/api/settings", nil)
	var body struct {
		Settings []settingDTO `json:"settings"`
	}
	decode(t, w, &body)
	if len(body.Settings) != 5 {
		t.Fatalf("got %d setting(s), want 5", len(body.Settings))
	}

	w = do(t, h, http.MethodPut, "/api/settings/"+domain.SettingMaxHops, map[string]any{"valueInt": 50})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var setting settingDTO
	decode(t, w, &setting)
	if setting.ValueInt != 50 || setting.Source != string(domain.SourceUser) {
		t.Errorf("the edit did not take: %+v", setting)
	}

	// The bounds are per key, and the rejection names the field.
	w = do(t, h, http.MethodPut, "/api/settings/"+domain.SettingFanoutFlagBP, map[string]any{"valueInt": 5000})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", w.Code, w.Body.String())
	}
	if _, named := fieldErrors(t, w)["valueInt"]; !named {
		t.Errorf("the rejection is %v", fieldErrors(t, w))
	}
}

// Every corpus row arrives with the words it must always be shown under, and so
// does the collection.
func TestListDefaults_CarriesTheNotice(t *testing.T) {
	h, _ := newTestServer(t)
	w := do(t, h, http.MethodGet, "/api/defaults", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var body struct {
		Defaults []clientDefaultDTO `json:"defaults"`
		Notice   string             `json:"notice"`
	}
	decode(t, w, &body)
	if body.Notice != domain.DefaultsNotice {
		t.Errorf("the list came back under %q", body.Notice)
	}
	if len(body.Defaults) == 0 {
		t.Fatal("no corpus rows came back")
	}
	for _, d := range body.Defaults {
		if d.Notice != domain.DefaultsNotice {
			t.Errorf("%s came back without the notice", d.Code)
		}
		if d.DocQuote == "" || d.DocURL == "" || d.VerifiedOn == "" {
			t.Errorf("%s came back without the quote, the page or the date: %+v", d.Code, d)
		}
	}
}

func TestUpdateDefault_RejectsARowNobodyCouldCheck(t *testing.T) {
	h, _ := newTestServer(t)
	good := map[string]any{
		"component": "nginx", "settingName": "proxy_connect_timeout", "value": "75s",
		"docQuote":   "proxy_connect_timeout 75s;",
		"docUrl":     "https://nginx.org/en/docs/http/ngx_http_proxy_module.html",
		"verifiedOn": "2026-09-16", "note": "",
	}
	w := do(t, h, http.MethodPut, "/api/defaults/nginx.proxy_connect_timeout", good)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var row clientDefaultDTO
	decode(t, w, &row)
	if row.Value != "75s" || row.Source != string(domain.SourceUser) {
		t.Errorf("the edit did not take: %+v", row)
	}

	for field, bad := range map[string]any{
		"docQuote":   "",
		"docUrl":     "the manual",
		"verifiedOn": "2026-13-01",
	} {
		body := map[string]any{}
		for k, v := range good {
			body[k] = v
		}
		body[field] = bad
		w := do(t, h, http.MethodPut, "/api/defaults/nginx.proxy_connect_timeout", body)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s = %v gave status %d, want 400", field, bad, w.Code)
			continue
		}
		if _, named := fieldErrors(t, w)[field]; !named {
			t.Errorf("%s: the rejection is %v", field, fieldErrors(t, w))
		}
	}
}

// The reading endpoint, end to end through the HTTP layer, on the same file the
// domain tests work out by hand.
func TestAnalyse(t *testing.T) {
	h, _ := newTestServer(t)
	source := strings.Join([]string{
		"gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full",
		"  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%",
		"    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none",
		"    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full",
	}, "\n") + "\n"

	w := do(t, h, http.MethodPost, "/api/analyse", map[string]any{
		"filename": "checkout.chain", "source": source,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var report reportDTO
	decode(t, w, &report)

	if report.WorstSpanDisplay != "91.500s" {
		t.Errorf("worst-case span = %q, want 91.500s", report.WorstSpanDisplay)
	}
	if report.LeafCeilingDisplay != "27.00×" {
		t.Errorf("ceiling = %q, want 27.00×", report.LeafCeilingDisplay)
	}
	if report.BudgetedDisplay != "10.80×" {
		t.Errorf("budgeted ceiling = %q, want 10.80×", report.BudgetedDisplay)
	}
	// The labels come from the domain, so no client can describe these figures
	// in its own words.
	if report.SpanLabel != domain.SpanLabel || report.CeilingLabel != domain.CeilingLabel ||
		report.BudgetedLabel != domain.BudgetedLabel {
		t.Error("a headline figure came back without the words it is always shown under")
	}
	if len(report.Findings) != 10 {
		t.Errorf("got %d finding(s), want 10", len(report.Findings))
	}
	if len(report.Nodes) != 4 {
		t.Fatalf("got %d hop(s), want 4", len(report.Nodes))
	}
	for _, n := range report.Nodes {
		if len(n.Terms) == 0 {
			t.Errorf("%s came back with no working", n.Name)
		}
		if n.Name == "checkout" {
			if n.HeadroomDisplay != "-11.650s" || !n.Inverted {
				t.Errorf("checkout headroom = %q (inverted %v)", n.HeadroomDisplay, n.Inverted)
			}
		}
	}
}

func TestAnalyse_WithNoBudgetTheSecondFigureIsAnEmDash(t *testing.T) {
	h, _ := newTestServer(t)
	w := do(t, h, http.MethodPost, "/api/analyse", map[string]any{
		"filename": "x.chain",
		"source":   "a timeout=30s attempts=3\n  b timeout=1s attempts=3\n",
	})
	var report reportDTO
	decode(t, w, &report)
	if report.BudgetDeclared {
		t.Fatal("a budget was reported where none is declared")
	}
	if report.BudgetedDisplay != "—" {
		t.Errorf("the second figure came back as %q; a 0.00× here is a figure nobody computed",
			report.BudgetedDisplay)
	}
	if report.NoBudgetNote == "" {
		t.Error("nothing explains the missing second figure")
	}
}

func TestAnalyse_RejectsAnEmptyOrOversizedFile(t *testing.T) {
	h, _ := newTestServer(t)

	w := do(t, h, http.MethodPost, "/api/analyse", map[string]any{"filename": "x", "source": ""})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", w.Code)
	}
	if _, named := fieldErrors(t, w)["source"]; !named {
		t.Errorf("the rejection is %v", fieldErrors(t, w))
	}

	w = do(t, h, http.MethodPost, "/api/analyse", map[string]any{
		"filename": "x", "source": strings.Repeat("x", domain.MaxChainBytes+1),
	})
	if w.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", w.Code)
	}
}

func TestRuns_CreateReadAndList(t *testing.T) {
	h, _ := newTestServer(t)
	source := "gateway timeout=30s attempts=3\n  api timeout=1s attempts=3\n"

	w := do(t, h, http.MethodPost, "/api/runs", map[string]any{
		"reference": "CHAIN-1", "title": "A saved reading", "filename": "saved.chain",
		"runDate": "2026-02-01", "source": source,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var created runDTO
	decode(t, w, &created)
	if created.ID == 0 || created.IsSample {
		t.Errorf("the saved run came back as %+v", created)
	}
	if created.SampleMarker != domain.SampleReferencePrefix {
		t.Errorf("the sample marker came back as %q", created.SampleMarker)
	}

	w = do(t, h, http.MethodGet, "/api/runs/1", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var read runDTO
	decode(t, w, &read)
	if read.SourceText != source {
		t.Error("the chain file did not come back verbatim")
	}

	w = do(t, h, http.MethodGet, "/api/runs?limit=10", nil)
	var list struct {
		Runs []runDTO `json:"runs"`
	}
	decode(t, w, &list)
	if len(list.Runs) != 1 {
		t.Errorf("got %d run(s), want 1", len(list.Runs))
	}

	// The natural key is the natural key.
	w = do(t, h, http.MethodPost, "/api/runs", map[string]any{
		"reference": "CHAIN-1", "title": "again", "filename": "saved.chain",
		"runDate": "2026-02-01", "source": source,
	})
	if w.Code != http.StatusConflict {
		t.Errorf("status %d, want 409: %s", w.Code, w.Body.String())
	}
}

func TestRuns_TheSampleMarkerIsReserved(t *testing.T) {
	h, _ := newTestServer(t)
	w := do(t, h, http.MethodPost, "/api/runs", map[string]any{
		"reference": domain.SampleReferencePrefix + "MINE", "title": "t", "filename": "f.chain",
		"runDate": "2026-02-01", "source": "a timeout=1s\n",
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", w.Code, w.Body.String())
	}
	if msg := fieldErrors(t, w)["reference"]; !strings.Contains(msg, domain.SampleReferencePrefix) {
		t.Errorf("the rejection is %q", msg)
	}
}

func TestRuns_BadInputIsRejectedByField(t *testing.T) {
	h, _ := newTestServer(t)
	tests := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"no reference", map[string]any{"reference": "", "title": "t", "filename": "f",
			"runDate": "2026-02-01", "source": "a timeout=1s\n"}, "reference"},
		{"a date that does not exist", map[string]any{"reference": "R", "title": "t", "filename": "f",
			"runDate": "2026-02-30", "source": "a timeout=1s\n"}, "runDate"},
		{"a date in the wrong shape", map[string]any{"reference": "R", "title": "t", "filename": "f",
			"runDate": "01/02/2026", "source": "a timeout=1s\n"}, "runDate"},
		{"no chain file", map[string]any{"reference": "R", "title": "t", "filename": "f",
			"runDate": "2026-02-01", "source": ""}, "source"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := do(t, h, http.MethodPost, "/api/runs", tc.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d, want 400: %s", w.Code, w.Body.String())
			}
			if _, named := fieldErrors(t, w)[tc.field]; !named {
				t.Errorf("the rejection is %v, and does not name %q", fieldErrors(t, w), tc.field)
			}
		})
	}
}

func TestRuns_BadIDIsRejected(t *testing.T) {
	h, _ := newTestServer(t)
	for _, path := range []string{"/api/runs/abc", "/api/runs/0", "/api/runs/-1"} {
		w := do(t, h, http.MethodGet, path, nil)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s gave status %d, want 400", path, w.Code)
		}
	}
	w := do(t, h, http.MethodGet, "/api/runs/999", nil)
	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", w.Code)
	}
}

// A driver error never reaches the client: it is logged at the boundary and
// reported as a plain 500.
func TestStoreFailuresBecomeAPlain500(t *testing.T) {
	h, store := newTestServer(t)
	store.failWith = errors.New("SQLITE_CORRUPT: the database disk image is malformed")

	w := do(t, h, http.MethodGet, "/api/rules", nil)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", w.Code)
	}
	if strings.Contains(w.Body.String(), "SQLITE_CORRUPT") {
		t.Errorf("the driver error reached the client: %s", w.Body.String())
	}
}

func TestProfileHeaderIsValidated(t *testing.T) {
	h, _ := newTestServer(t)
	r := httptest.NewRequest(http.MethodGet, "/api/rules", nil)
	r.Header.Set("X-Profile-Id", "not-a-number")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", w.Code)
	}
	if _, named := fieldErrors(t, w)["X-Profile-Id"]; !named {
		t.Errorf("the rejection is %v", fieldErrors(t, w))
	}
}
