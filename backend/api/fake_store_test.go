package api

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
)

// fakeStore is an in-memory domain.Store.
//
// The handlers are tested against this rather than against SQLite, which is the
// point of the interface being declared in the domain: the HTTP layer can be
// exercised with no database at all, and a test that fails here has found a
// problem in the HTTP layer rather than in a query.
type fakeStore struct {
	rules    map[string]domain.Rule
	settings map[string]domain.Setting
	defaults map[string]domain.ClientDefault
	runs     map[int64]domain.Run
	nextID   int64

	failWith error
}

func newFakeStore() *fakeStore {
	f := &fakeStore{
		rules:    map[string]domain.Rule{},
		settings: map[string]domain.Setting{},
		defaults: map[string]domain.ClientDefault{},
		runs:     map[int64]domain.Run{},
		nextID:   1,
	}
	tiers := map[string]domain.Tier{
		domain.RuleNoFields: 4, domain.RuleBareField: 4, domain.RuleUnknownKey: 4,
		domain.RuleDuplicateKey: 4, domain.RuleBadDuration: 4, domain.RuleBadNumber: 4,
		domain.RuleIndent: 4, domain.RuleNoTimeout: 4,
		domain.RuleDeadlineInverted: 1, domain.RuleChildOutlives: 1,
		domain.RuleZeroHeadroom: 2, domain.RuleCapBelowBase: 2, domain.RuleNoBudget: 2,
		domain.RuleNoJitter: 3, domain.RuleFactorFlat: 3, domain.RuleCapNeverUsed: 3,
	}
	id := int64(1)
	for _, code := range domain.AllRuleCodes() {
		f.rules[code] = domain.Rule{
			ID: id, Code: code, Title: "rule " + code, Tier: tiers[code],
			Rationale: "why " + code, LeavesOpen: "what " + code + " does not settle",
			Active: true, Source: domain.SourceSeed,
		}
		id++
	}
	for _, s := range []domain.Setting{
		{Key: domain.SettingMaxHops, Label: "Most hops one chain file carries", Unit: "hops", ValueInt: 200},
		{Key: domain.SettingMaxFindings, Label: "Most findings one report carries", Unit: "findings", ValueInt: 500},
		{Key: domain.SettingMaxFileBytes, Label: "Largest chain file this app will read", Unit: "bytes", ValueInt: 200000},
		{Key: domain.SettingExcerptChars, Label: "How much of a hop line is quoted back", Unit: "characters", ValueInt: 120},
		{Key: domain.SettingFanoutFlagBP, Label: "Fan-out at which an unbudgeted retry is reported", Unit: "basis points", ValueInt: 80000},
	} {
		s.ID = id
		s.Source = domain.SourceSeed
		f.settings[s.Key] = s
		id++
	}
	f.defaults["nginx.proxy_connect_timeout"] = domain.ClientDefault{
		ID: id, Code: "nginx.proxy_connect_timeout", Component: "nginx",
		SettingName: "proxy_connect_timeout", Value: "60s",
		DocQuote:   "proxy_connect_timeout 60s;",
		DocURL:     "https://nginx.org/en/docs/http/ngx_http_proxy_module.html",
		VerifiedOn: "2026-09-16", Source: domain.SourceSeed,
	}
	return f
}

func (f *fakeStore) ListRules(_ context.Context, _ int64, includeRetired bool) ([]domain.Rule, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Rule{}
	for _, r := range f.rules {
		if !r.Active && !includeRetired {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *fakeStore) GetRule(_ context.Context, _ int64, code string) (domain.Rule, error) {
	if f.failWith != nil {
		return domain.Rule{}, f.failWith
	}
	r, ok := f.rules[code]
	if !ok {
		return domain.Rule{}, fmt.Errorf("get rule: %w", domain.ErrNotFound)
	}
	return r, nil
}

func (f *fakeStore) UpdateRule(_ context.Context, _ int64, code string, in domain.RuleUpdate) (domain.Rule, error) {
	if f.failWith != nil {
		return domain.Rule{}, f.failWith
	}
	r, ok := f.rules[code]
	if !ok {
		return domain.Rule{}, fmt.Errorf("update rule: %w", domain.ErrNotFound)
	}
	r.Title, r.Tier, r.Rationale, r.LeavesOpen = in.Title, in.Tier, in.Rationale, in.LeavesOpen
	r.Source = domain.SourceUser
	f.rules[code] = r
	return r, nil
}

func (f *fakeStore) SetRuleActive(_ context.Context, _ int64, code string, active bool) (domain.Rule, error) {
	if f.failWith != nil {
		return domain.Rule{}, f.failWith
	}
	r, ok := f.rules[code]
	if !ok {
		return domain.Rule{}, fmt.Errorf("set rule active: %w", domain.ErrNotFound)
	}
	r.Active = active
	r.Source = domain.SourceUser
	f.rules[code] = r
	return r, nil
}

func (f *fakeStore) ListSettings(_ context.Context, _ int64) ([]domain.Setting, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Setting{}
	for _, s := range f.settings {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (f *fakeStore) UpdateSetting(_ context.Context, _ int64, key string, valueInt int64) (domain.Setting, error) {
	if f.failWith != nil {
		return domain.Setting{}, f.failWith
	}
	s, ok := f.settings[key]
	if !ok {
		return domain.Setting{}, fmt.Errorf("update setting: %w", domain.ErrNotFound)
	}
	s.ValueInt = valueInt
	s.Source = domain.SourceUser
	f.settings[key] = s
	return s, nil
}

func (f *fakeStore) ListClientDefaults(_ context.Context, _ int64) ([]domain.ClientDefault, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.ClientDefault{}
	for _, d := range f.defaults {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (f *fakeStore) UpdateClientDefault(_ context.Context, _ int64, code string, in domain.ClientDefaultUpdate) (domain.ClientDefault, error) {
	if f.failWith != nil {
		return domain.ClientDefault{}, f.failWith
	}
	d, ok := f.defaults[code]
	if !ok {
		return domain.ClientDefault{}, fmt.Errorf("update default: %w", domain.ErrNotFound)
	}
	d.Component, d.SettingName, d.Value = in.Component, in.SettingName, in.Value
	d.DocQuote, d.DocURL, d.VerifiedOn, d.Note = in.DocQuote, in.DocURL, in.VerifiedOn, in.Note
	d.Source = domain.SourceUser
	f.defaults[code] = d
	return d, nil
}

func (f *fakeStore) ListRuns(_ context.Context, _ int64, limit int) ([]domain.Run, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []domain.Run{}
	for _, r := range f.runs {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) GetRun(_ context.Context, _ int64, id int64) (domain.Run, error) {
	if f.failWith != nil {
		return domain.Run{}, f.failWith
	}
	r, ok := f.runs[id]
	if !ok {
		return domain.Run{}, fmt.Errorf("get run: %w", domain.ErrNotFound)
	}
	return r, nil
}

func (f *fakeStore) CreateRun(_ context.Context, _ int64, in domain.RunInput, report domain.Report) (domain.Run, error) {
	if f.failWith != nil {
		return domain.Run{}, f.failWith
	}
	for _, r := range f.runs {
		if strings.EqualFold(r.Reference, in.Reference) {
			return domain.Run{}, fmt.Errorf("save run: %w", domain.ErrDuplicate)
		}
	}
	run := domain.Run{
		ID: f.nextID, Reference: in.Reference, Title: in.Title, Filename: in.Filename,
		RunDate: in.RunDate, Source: in.Source,
		LineCount: report.LineCount, HopCount: report.HopCount, FindingCount: len(report.Findings),
		WorstSpanMillis: report.WorstSpanMillis, WorstSpanKnown: report.WorstSpanKnown,
		LeafCeilingBP: report.LeafCeilingBP, LeafCeilingPath: report.LeafCeilingPath,
		BudgetedBP: report.BudgetedCeilingBP, BudgetDeclared: report.BudgetDeclared,
		Provenance: domain.SourceUser, Findings: report.Findings,
	}
	f.nextID++
	f.runs[run.ID] = run
	return run, nil
}
