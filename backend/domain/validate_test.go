package domain

import (
	"strings"
	"testing"
)

func validRunInput() RunInput {
	return RunInput{
		Reference: "CHECKOUT-JAN",
		Title:     "The checkout chain as of this morning",
		Filename:  "checkout.chain",
		RunDate:   Date{Year: 2026, Month: 1, Day: 12},
		Source:    "gateway timeout=30s\n",
	}
}

func TestRunInputValidate_AcceptsAWellFormedRun(t *testing.T) {
	if errs := validRunInput().Validate(); !errs.OK() {
		t.Errorf("a well-formed run was rejected: %v", errs)
	}
}

// The sample marker is reserved in BOTH directions. The demo seed applies it to
// every row it writes, and this stops anybody applying it to their own work —
// without which a real chain saved as DEMO-CHECKOUT would be shown back to them
// under a SAMPLE badge, which is a false statement about their own work.
func TestRunInputValidate_TheSampleMarkerIsReserved(t *testing.T) {
	for _, ref := range []string{"DEMO-0001", "demo-checkout", "Demo-x"} {
		in := validRunInput()
		in.Reference = ref
		errs := in.Validate()
		if errs.OK() {
			t.Errorf("%q was accepted as somebody's own reference", ref)
			continue
		}
		if !strings.Contains(errs["reference"], SampleReferencePrefix) {
			t.Errorf("%q was rejected for the wrong reason: %q", ref, errs["reference"])
		}
	}
}

func TestRunInputValidate_RejectsEachFieldByName(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(*RunInput)
		field string
	}{
		{"no reference", func(in *RunInput) { in.Reference = "" }, "reference"},
		{"a reference far too long", func(in *RunInput) { in.Reference = strings.Repeat("x", 41) }, "reference"},
		{"no title", func(in *RunInput) { in.Title = "" }, "title"},
		{"no filename", func(in *RunInput) { in.Filename = "" }, "filename"},
		{"no date", func(in *RunInput) { in.RunDate = Date{} }, "runDate"},
		{"no chain file", func(in *RunInput) { in.Source = "" }, "source"},
		{"a chain file larger than this app stores",
			func(in *RunInput) { in.Source = strings.Repeat("x", MaxChainBytes+1) }, "source"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := validRunInput()
			tc.edit(&in)
			errs := in.Validate()
			if errs.OK() {
				t.Fatal("this input was accepted")
			}
			if _, named := errs[tc.field]; !named {
				t.Errorf("the rejection names %v, not %q", errs, tc.field)
			}
		})
	}
}

func TestRuleUpdateValidate(t *testing.T) {
	good := RuleUpdate{Title: "A hop's timeout covers what it calls.", Tier: 1,
		Rationale: "why", LeavesOpen: "what it does not settle"}
	if errs := good.Validate(); !errs.OK() {
		t.Errorf("a well-formed rule edit was rejected: %v", errs)
	}

	tests := []struct {
		name  string
		edit  func(*RuleUpdate)
		field string
	}{
		{"no title", func(u *RuleUpdate) { u.Title = "" }, "title"},
		{"a tier below the scale", func(u *RuleUpdate) { u.Tier = 0 }, "tier"},
		{"a tier above the scale", func(u *RuleUpdate) { u.Tier = 5 }, "tier"},
		{"no reason", func(u *RuleUpdate) { u.Rationale = "" }, "rationale"},
		// A finding with nothing written here claims to settle more than it
		// does, so the field is required rather than optional.
		{"nothing left open", func(u *RuleUpdate) { u.LeavesOpen = "" }, "leavesOpen"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := good
			tc.edit(&u)
			errs := u.Validate()
			if _, named := errs[tc.field]; !named {
				t.Errorf("the rejection names %v, not %q", errs, tc.field)
			}
		})
	}
}

func validDefault() ClientDefaultUpdate {
	return ClientDefaultUpdate{
		Component: "nginx", SettingName: "proxy_connect_timeout", Value: "60s",
		DocQuote:   "proxy_connect_timeout 60s;",
		DocURL:     "https://nginx.org/en/docs/http/ngx_http_proxy_module.html",
		VerifiedOn: "2026-09-16", Note: "",
	}
}

func TestClientDefaultUpdateValidate(t *testing.T) {
	if errs := validDefault().Validate(); !errs.OK() {
		t.Errorf("a well-formed corpus row was rejected: %v", errs)
	}

	tests := []struct {
		name  string
		edit  func(*ClientDefaultUpdate)
		field string
	}{
		{"no component", func(u *ClientDefaultUpdate) { u.Component = "" }, "component"},
		{"no setting name", func(u *ClientDefaultUpdate) { u.SettingName = "" }, "settingName"},
		{"no value", func(u *ClientDefaultUpdate) { u.Value = "" }, "value"},
		// A row with no quote is a row nobody can check, which is the one thing
		// a corpus must never ship.
		{"no quote", func(u *ClientDefaultUpdate) { u.DocQuote = "" }, "docQuote"},
		{"no page", func(u *ClientDefaultUpdate) { u.DocURL = "" }, "docUrl"},
		{"a page that is not a web address", func(u *ClientDefaultUpdate) { u.DocURL = "the manual" }, "docUrl"},
		{"no date", func(u *ClientDefaultUpdate) { u.VerifiedOn = "" }, "verifiedOn"},
		// A shape check would let this through; ParseDate does not.
		{"a month that does not exist", func(u *ClientDefaultUpdate) { u.VerifiedOn = "2026-13-01" }, "verifiedOn"},
		{"a day that does not exist", func(u *ClientDefaultUpdate) { u.VerifiedOn = "2026-02-30" }, "verifiedOn"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := validDefault()
			tc.edit(&u)
			errs := u.Validate()
			if _, named := errs[tc.field]; !named {
				t.Errorf("the rejection names %v, not %q", errs, tc.field)
			}
		})
	}
}

func TestSettingUpdateValidate(t *testing.T) {
	tests := []struct {
		key   string
		value int64
		ok    bool
	}{
		{SettingMaxHops, 200, true},
		{SettingMaxHops, 0, false},
		{SettingMaxHops, 20000, false},
		{SettingFanoutFlagBP, 80000, true},
		// Below 1.00× every hop that retries at all would be reported, which is
		// not a threshold.
		{SettingFanoutFlagBP, 5000, false},
		{SettingExcerptChars, 120, true},
		{SettingExcerptChars, 5000, false},
	}
	for _, tc := range tests {
		errs := SettingUpdate{ValueInt: tc.value}.Validate(tc.key)
		if errs.OK() != tc.ok {
			t.Errorf("%s = %d: accepted %v, want %v (%v)", tc.key, tc.value, errs.OK(), tc.ok, errs)
		}
	}
}

func TestSourceProvenance(t *testing.T) {
	if !SourceSeed.IsDefault() || SourceUser.IsDefault() {
		t.Error("provenance is the wrong way round")
	}
	if !SourceSeed.Valid() || !SourceUser.Valid() || Source("other").Valid() {
		t.Error("Valid accepts something outside the two values")
	}
}

func TestTierLabels(t *testing.T) {
	tests := []struct {
		tier Tier
		want string
		in   bool
	}{
		{1, "deadline", true},
		{2, "setting", true},
		{3, "habit", true},
		{4, "syntax", true},
		{9, "outside the four-step scale", false},
	}
	for _, tc := range tests {
		if got := tc.tier.Label(); got != tc.want {
			t.Errorf("Tier(%d).Label() = %q, want %q", tc.tier, got, tc.want)
		}
		if got := tc.tier.InScale(); got != tc.in {
			t.Errorf("Tier(%d).InScale() = %v", tc.tier, got)
		}
	}
}
