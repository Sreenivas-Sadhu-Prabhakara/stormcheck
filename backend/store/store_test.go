package store_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/store"
)

// Every test here makes its own database file in its own temporary directory
// and throws it away again. There is nothing to start first, nothing to wait
// for, and nothing that can be left running, so no test in this file has a
// reason to skip itself.
func newStore(t *testing.T, mode store.SeedMode) *store.SQLite {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if _, err := store.Migrate(ctx, db.DB()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := store.Seed(ctx, db.DB(), mode); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return db
}

const profile1 = domain.DefaultProfileID

func TestMigrate_AppliesEveryFileOnceAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "mig.db")
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	first, err := store.Migrate(ctx, db.DB())
	if err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if len(first) == 0 {
		t.Fatal("the first migrate applied nothing")
	}
	second, err := store.Migrate(ctx, db.DB())
	if err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if len(second) != 0 {
		t.Errorf("the second migrate applied %v", second)
	}

	var n int
	if err := db.DB().QueryRowContext(ctx, `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	if n != len(first) {
		t.Errorf("the ledger holds %d row(s) for %d applied file(s)", n, len(first))
	}
}

// A migration that fails part-way leaves nothing behind: the ledger is
// unchanged and the objects its first statement made are gone.
func TestMigrate_AFailingMigrationRollsBackEntirely(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "tx.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if _, err := store.Migrate(ctx, db.DB()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	fsys := failingMigration{}
	if _, err := store.MigrateFS(ctx, db.DB(), fsys, "migrations", schemaMigrationsDDL); err == nil {
		t.Fatal("a migration whose second statement is not SQL was accepted")
	}

	var ledger int
	if err := db.DB().QueryRowContext(ctx,
		`SELECT count(*) FROM schema_migrations WHERE version = '9999'`).Scan(&ledger); err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	if ledger != 0 {
		t.Errorf("the ledger records a migration that failed")
	}
	var present int
	if err := db.DB().QueryRowContext(ctx,
		`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'tx_probe'`).Scan(&present); err != nil {
		t.Fatalf("read the catalogue: %v", err)
	}
	if present != 0 {
		t.Errorf("the failed migration left a table behind")
	}
}

func TestSeed_TheReferenceSeedIsIdempotentValueByValue(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)

	before := snapshot(t, db.DB())
	if err := store.Seed(ctx, db.DB(), store.SeedNone); err != nil {
		t.Fatalf("second seed: %v", err)
	}
	after := snapshot(t, db.DB())
	if before != after {
		t.Errorf("re-applying the reference seed changed something:\n%s\n---\n%s", before, after)
	}
}

// The merge rule, both halves in one run: a row somebody edited survives, and a
// row nobody touched is brought up to date.
func TestSeed_ProvenanceProtectsAnEditAndUpdatesAnUntouchedRow(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)

	edited, err := db.UpdateSetting(ctx, profile1, domain.SettingMaxHops, 42)
	if err != nil {
		t.Fatalf("update a setting: %v", err)
	}
	if edited.Source != domain.SourceUser {
		t.Fatalf("a write through the app left source = %q", edited.Source)
	}

	// And a row that is still the seed's, moved behind the app's back so the
	// check cannot pass on the seed being a no-op.
	if _, err := db.DB().ExecContext(ctx,
		`UPDATE analysis_setting SET value_int = 7 WHERE profile_id = ? AND setting_key = ?`,
		profile1, domain.SettingMaxFindings); err != nil {
		t.Fatalf("move an untouched row: %v", err)
	}

	if err := store.Seed(ctx, db.DB(), store.SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}

	settings, err := db.ListSettings(ctx, profile1)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	byKey := map[string]domain.Setting{}
	for _, s := range settings {
		byKey[s.Key] = s
	}
	if got := byKey[domain.SettingMaxHops]; got.ValueInt != 42 || got.Source != domain.SourceUser {
		t.Errorf("the edited row is now %d (%s); the seed overwrote somebody's own value",
			got.ValueInt, got.Source)
	}
	if got := byKey[domain.SettingMaxFindings]; got.ValueInt != 500 || got.Source != domain.SourceSeed {
		t.Errorf("the untouched row is now %d (%s); a corrected default did not reach it",
			got.ValueInt, got.Source)
	}
}

func TestSeed_TheDemoSeedIsOptIn(t *testing.T) {
	ctx := context.Background()

	plain := newStore(t, store.SeedNone)
	runs, err := plain.ListRuns(ctx, profile1, 0)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 0 {
		t.Errorf("a plain start has %d saved run(s) in it", len(runs))
	}

	demo := newStore(t, store.SeedDemo)
	runs, err = demo.ListRuns(ctx, profile1, 0)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) == 0 {
		t.Fatal("--seed=demo left the saved runs empty")
	}
	for _, r := range runs {
		if !strings.HasPrefix(r.Reference, domain.SampleReferencePrefix) {
			t.Errorf("the demo seed wrote %q, which carries no sample marker", r.Reference)
		}
		if !r.IsSample() {
			t.Errorf("%q is not reported as a sample", r.Reference)
		}
		if r.Provenance != domain.SourceUser {
			t.Errorf("%q is source = %q; a demo row stands for somebody's own file, not for a default",
				r.Reference, r.Provenance)
		}
	}
}

// The sample rows are the checker's own output. If the checker changes and the
// seed does not, this goes red rather than the sample quietly becoming a fiction
// about what this app does.
func TestDemoSeedIsWhatTheCheckerProduces(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedDemo)

	rules, err := db.ListRules(ctx, profile1, false)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	settings, err := db.ListSettings(ctx, profile1)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	corpus := domain.NewRuleSet(rules)
	checkSettings := domain.CheckSettingsFrom(settings)

	runs, err := db.ListRuns(ctx, profile1, 0)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) < 3 {
		t.Fatalf("the demo seed carries %d run(s), want at least 3", len(runs))
	}

	sawClean := false
	for _, summary := range runs {
		full, err := db.GetRun(ctx, profile1, summary.ID)
		if err != nil {
			t.Fatalf("get %s: %v", summary.Reference, err)
		}
		rederived := domain.Analyse(full.Source, full.Filename, corpus, checkSettings)

		if len(full.Findings) == 0 {
			sawClean = true
		}
		if full.FindingCount != len(rederived.Findings) {
			t.Errorf("%s: the seed stores %d finding(s); reading the stored file gives %d",
				full.Reference, full.FindingCount, len(rederived.Findings))
			continue
		}
		if full.WorstSpanMillis != rederived.WorstSpanMillis {
			t.Errorf("%s: the seed stores a span of %s; reading the stored file gives %s",
				full.Reference, domain.FormatMillis(full.WorstSpanMillis),
				domain.FormatMillis(rederived.WorstSpanMillis))
		}
		if full.LeafCeilingBP != rederived.LeafCeilingBP || full.LeafCeilingPath != rederived.LeafCeilingPath {
			t.Errorf("%s: the seed stores a ceiling of %s at %q; reading the stored file gives %s at %q",
				full.Reference, domain.FormatTimes(full.LeafCeilingBP), full.LeafCeilingPath,
				domain.FormatTimes(rederived.LeafCeilingBP), rederived.LeafCeilingPath)
		}
		if full.BudgetedBP != rederived.BudgetedCeilingBP || full.BudgetDeclared != rederived.BudgetDeclared {
			t.Errorf("%s: the seed stores a budgeted ceiling of %s (declared %v); reading the stored file gives %s (declared %v)",
				full.Reference, domain.FormatTimes(full.BudgetedBP), full.BudgetDeclared,
				domain.FormatTimes(rederived.BudgetedCeilingBP), rederived.BudgetDeclared)
		}
		if full.HopCount != rederived.HopCount || full.LineCount != rederived.LineCount {
			t.Errorf("%s: the seed stores %d hop(s) over %d line(s); reading the stored file gives %d over %d",
				full.Reference, full.HopCount, full.LineCount, rederived.HopCount, rederived.LineCount)
		}
		for i, stored := range full.Findings {
			live := rederived.Findings[i]
			if stored.RuleCode != live.RuleCode || stored.Line != live.Line ||
				stored.Detail != live.Detail || stored.HopPath != live.HopPath {
				t.Errorf("%s finding %d: the seed says %s on line %d (%q); reading the stored file gives %s on line %d (%q)",
					full.Reference, i+1, stored.RuleCode, stored.Line, stored.Detail,
					live.RuleCode, live.Line, live.Detail)
			}
			// And the wording came out of the rule book, not out of the seed
			// file, so the sample cannot disagree with the rules it was made
			// under.
			if stored.RuleTitle != live.RuleTitle || stored.LeavesOpen != live.LeavesOpen {
				t.Errorf("%s finding %d: the stored wording is not the rule book's", full.Reference, i+1)
			}
		}
	}
	// One of the samples has to be clean, or the demo data would say that every
	// chain file this app reads has something wrong with it.
	if !sawClean {
		t.Error("no sample run is free of findings")
	}
}

func TestRules_TheSeedShipsOneRowPerCodeTheCheckerCanEmit(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)

	rules, err := db.ListRules(ctx, profile1, true)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	byCode := map[string]domain.Rule{}
	for _, r := range rules {
		byCode[r.Code] = r
	}
	for _, code := range domain.AllRuleCodes() {
		rule, ok := byCode[code]
		if !ok {
			t.Errorf("the checker can emit %s and db/seed/reference.sql carries no rule for it", code)
			continue
		}
		if !rule.Tier.InScale() {
			t.Errorf("%s is tier %d, outside the four-step scale", code, rule.Tier)
		}
		if strings.TrimSpace(rule.LeavesOpen) == "" {
			t.Errorf("%s ships with nothing under 'leaves open'", code)
		}
		if rule.Source != domain.SourceSeed {
			t.Errorf("%s ships as %q, not as a default", code, rule.Source)
		}
	}
	// And nothing is shipped that the checker cannot emit, which would be a rule
	// somebody could switch off to no effect.
	known := map[string]bool{}
	for _, c := range domain.AllRuleCodes() {
		known[c] = true
	}
	for _, r := range rules {
		if !known[r.Code] {
			t.Errorf("the seed ships %s and the checker never emits it", r.Code)
		}
	}
}

// Every row of the defaults corpus can be checked by somebody who wants to: it
// quotes a sentence, names the page that sentence is on, and says when the page
// was last opened. A row with any of the three missing is a row that has to be
// believed.
func TestClientDefaults_EveryRowCanBeChecked(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)

	defaults, err := db.ListClientDefaults(ctx, profile1)
	if err != nil {
		t.Fatalf("list defaults: %v", err)
	}
	if len(defaults) < 10 {
		t.Fatalf("the corpus carries %d row(s); it is meant to start at about ten", len(defaults))
	}
	for _, d := range defaults {
		update := domain.ClientDefaultUpdate{
			Component: d.Component, SettingName: d.SettingName, Value: d.Value,
			DocQuote: d.DocQuote, DocURL: d.DocURL, VerifiedOn: d.VerifiedOn, Note: d.Note,
		}
		if errs := update.Validate(); !errs.OK() {
			t.Errorf("the shipped row %s would be rejected by this app's own validation: %v", d.Code, errs)
		}
		if d.Source != domain.SourceSeed {
			t.Errorf("%s ships as %q, not as a default", d.Code, d.Source)
		}
	}
}

// The corpus is a table the arithmetic never reads. Nothing here can prove a
// negative about every future caller, but this does prove the one thing that
// matters: rewriting every row of it does not move a single figure in a report.
func TestClientDefaults_ChangingThemMovesNoFigure(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedDemo)

	rules, err := db.ListRules(ctx, profile1, false)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	settings, err := db.ListSettings(ctx, profile1)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	runs, err := db.ListRuns(ctx, profile1, 0)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	full, err := db.GetRun(ctx, profile1, runs[0].ID)
	if err != nil {
		t.Fatalf("get run: %v", err)
	}
	before := domain.Analyse(full.Source, full.Filename,
		domain.NewRuleSet(rules), domain.CheckSettingsFrom(settings))

	defaults, err := db.ListClientDefaults(ctx, profile1)
	if err != nil {
		t.Fatalf("list defaults: %v", err)
	}
	for _, d := range defaults {
		if _, err := db.UpdateClientDefault(ctx, profile1, d.Code, domain.ClientDefaultUpdate{
			Component: "nonsense", SettingName: "nonsense", Value: "999999h",
			DocQuote: "nonsense", DocURL: "https://example.invalid/nonsense",
			VerifiedOn: "1999-01-01", Note: "nonsense",
		}); err != nil {
			t.Fatalf("rewrite %s: %v", d.Code, err)
		}
	}

	rules, err = db.ListRules(ctx, profile1, false)
	if err != nil {
		t.Fatalf("list rules again: %v", err)
	}
	settings, err = db.ListSettings(ctx, profile1)
	if err != nil {
		t.Fatalf("list settings again: %v", err)
	}
	after := domain.Analyse(full.Source, full.Filename,
		domain.NewRuleSet(rules), domain.CheckSettingsFrom(settings))

	if before.WorstSpanMillis != after.WorstSpanMillis ||
		before.LeafCeilingBP != after.LeafCeilingBP ||
		before.BudgetedCeilingBP != after.BudgetedCeilingBP ||
		len(before.Findings) != len(after.Findings) {
		t.Error("rewriting every row of the defaults corpus moved a figure in a report")
	}
}

func TestRules_AWriteThroughTheAppFlipsProvenanceForGood(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)

	before, err := db.GetRule(ctx, profile1, domain.RuleNoJitter)
	if err != nil {
		t.Fatalf("get rule: %v", err)
	}
	if before.Source != domain.SourceSeed {
		t.Fatalf("a freshly seeded rule is %q", before.Source)
	}

	after, err := db.SetRuleActive(ctx, profile1, domain.RuleNoJitter, false)
	if err != nil {
		t.Fatalf("retire: %v", err)
	}
	if after.Active {
		t.Error("the rule is still active after being retired")
	}
	if after.Source != domain.SourceUser {
		t.Errorf("retiring a rule left source = %q", after.Source)
	}

	// The reference seed must not switch it back on.
	if err := store.Seed(ctx, db.DB(), store.SeedNone); err != nil {
		t.Fatalf("re-seed: %v", err)
	}
	again, err := db.GetRule(ctx, profile1, domain.RuleNoJitter)
	if err != nil {
		t.Fatalf("get rule again: %v", err)
	}
	if again.Active {
		t.Error("the reference seed switched a retired rule back on")
	}

	// And a retired rule is out of the rule book the checker reads.
	active, err := db.ListRules(ctx, profile1, false)
	if err != nil {
		t.Fatalf("list active rules: %v", err)
	}
	if domain.NewRuleSet(active).Has(domain.RuleNoJitter) {
		t.Error("a retired rule is still in the rule set")
	}
}

func TestRuns_SaveAndReadBack(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)

	rules, settings := corpusOf(t, db)
	source := "gateway timeout=30s attempts=3\n  api timeout=1s attempts=3\n"
	report := domain.Analyse(source, "saved.chain", rules, settings)

	in := domain.RunInput{
		Reference: "CHAIN-1", Title: "A saved reading", Filename: "saved.chain",
		RunDate: mustDate(t, "2026-02-01"), Source: source,
	}
	saved, err := db.CreateRun(ctx, profile1, in, report)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if saved.ID == 0 {
		t.Fatal("the saved run has no id")
	}
	if saved.Provenance != domain.SourceUser {
		t.Errorf("a saved run is source = %q", saved.Provenance)
	}

	read, err := db.GetRun(ctx, profile1, saved.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if read.Source != source {
		t.Error("the chain file did not come back verbatim")
	}
	if read.FindingCount != len(report.Findings) || len(read.Findings) != len(report.Findings) {
		t.Errorf("stored %d finding(s), read back %d", len(report.Findings), len(read.Findings))
	}
	if read.WorstSpanMillis != report.WorstSpanMillis {
		t.Errorf("span came back as %s, want %s",
			domain.FormatMillis(read.WorstSpanMillis), domain.FormatMillis(report.WorstSpanMillis))
	}
	for i, f := range read.Findings {
		if f.LeavesOpen == "" {
			t.Errorf("finding %d came back with nothing under 'leaves open'", i+1)
		}
	}

	// The natural key is the natural key.
	if _, err := db.CreateRun(ctx, profile1, in, report); !errors.Is(err, domain.ErrDuplicate) {
		t.Errorf("saving the same reference twice gave %v, want a duplicate", err)
	}
}

// A report that stops short is not the whole list, and a run saved from one
// would be a count nobody could reproduce.
func TestRuns_AnIncompleteReportIsNotSaved(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)
	rules, _ := corpusOf(t, db)

	tight := domain.CheckSettingsFrom([]domain.Setting{{Key: domain.SettingMaxFindings, ValueInt: 1}})
	source := "gateway timeout=30s attempts=3 base=1s cap=1h jitter=none\n  api timeout=1s attempts=3\n"
	report := domain.Analyse(source, "big.chain", rules, tight)
	if !report.Truncated {
		t.Fatalf("this fixture no longer truncates: %d finding(s)", len(report.Findings))
	}

	_, err := db.CreateRun(ctx, profile1, domain.RunInput{
		Reference: "CHAIN-2", Title: "t", Filename: "big.chain",
		RunDate: mustDate(t, "2026-02-01"), Source: source,
	}, report)
	if err == nil {
		t.Error("a truncated report was saved as though it were the whole list")
	}
}

// Profile isolation, read side: profile 2 cannot see profile 1's rows.
func TestProfileIsolation_ReadSide(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)
	rules, settings := corpusOf(t, db)

	source := "gateway timeout=30s\n"
	report := domain.Analyse(source, "p1.chain", rules, settings)
	saved, err := db.CreateRun(ctx, profile1, domain.RunInput{
		Reference: "P1", Title: "profile one", Filename: "p1.chain",
		RunDate: mustDate(t, "2026-02-01"), Source: source,
	}, report)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if _, err := db.DB().ExecContext(ctx,
		`INSERT INTO profiles (id, name) VALUES (2, 'second')`); err != nil {
		t.Fatalf("make a second profile: %v", err)
	}

	runs, err := db.ListRuns(ctx, 2, 0)
	if err != nil {
		t.Fatalf("list as profile 2: %v", err)
	}
	if len(runs) != 0 {
		t.Errorf("profile 2 can see %d of profile 1's run(s)", len(runs))
	}
	// And by id, which is the way a client would try it.
	if _, err := db.GetRun(ctx, 2, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile 2 reading profile 1's run gave %v, want not-found", err)
	}
	// A row belonging to another profile is not found, never forbidden: the
	// caller must not be able to tell the two apart.
	if _, err := db.GetRule(ctx, 2, domain.RuleNoJitter); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile 2 reading profile 1's rule gave %v, want not-found", err)
	}
	if _, err := db.UpdateSetting(ctx, 2, domain.SettingMaxHops, 5); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile 2 writing profile 1's setting gave %v, want not-found", err)
	}
}

// Profile isolation, WRITE side. This is the case the read-side test above does
// not catch: a single-column REFERENCES parent(id) accepts a profile-2 child
// pointing at profile 1's parent row, and the tenancy is then enforced by
// nothing at all. The keys in db/migrations are composite, so this must fail.
func TestProfileIsolation_ACrossTenantInsertMustFail(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedNone)
	rules, settings := corpusOf(t, db)

	source := "gateway timeout=30s\n"
	report := domain.Analyse(source, "p1.chain", rules, settings)
	saved, err := db.CreateRun(ctx, profile1, domain.RunInput{
		Reference: "P1", Title: "profile one", Filename: "p1.chain",
		RunDate: mustDate(t, "2026-02-01"), Source: source,
	}, report)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := db.DB().ExecContext(ctx,
		`INSERT INTO profiles (id, name) VALUES (2, 'second')`); err != nil {
		t.Fatalf("make a second profile: %v", err)
	}

	// A finding belonging to profile 2, pointing at profile 1's run.
	_, err = db.DB().ExecContext(ctx, `
		INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier)
		VALUES (2, ?, 1, ?, 1, 1)`, saved.ID, domain.RuleNoJitter)
	if err == nil {
		t.Fatal("a profile-2 finding was attached to profile 1's run; the foreign key is not composite")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "foreign key") {
		t.Errorf("the insert failed for the wrong reason: %v", err)
	}
}

// A shipped rule code is a NAME, and a name is the thing a later version
// renames. Without ON UPDATE CASCADE the rename is impossible on any install
// that has saved a run mentioning that rule.
func TestRules_ARenamedCodeTakesItsSavedFindingsWithIt(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedDemo)

	var before int
	if err := db.DB().QueryRowContext(ctx,
		`SELECT count(*) FROM chain_finding WHERE profile_id = ? AND rule_code = ?`,
		profile1, domain.RuleNoJitter).Scan(&before); err != nil {
		t.Fatalf("count findings: %v", err)
	}
	if before == 0 {
		t.Fatalf("the demo seed saves no finding for %s, so this proves nothing", domain.RuleNoJitter)
	}

	if _, err := db.DB().ExecContext(ctx,
		`UPDATE check_rule SET code = ? WHERE profile_id = ? AND code = ?`,
		domain.RuleNoJitter+"-V2", profile1, domain.RuleNoJitter); err != nil {
		t.Fatalf("rename a shipped rule on an install that has used it: %v", err)
	}

	var after int
	if err := db.DB().QueryRowContext(ctx,
		`SELECT count(*) FROM chain_finding WHERE profile_id = ? AND rule_code = ?`,
		profile1, domain.RuleNoJitter+"-V2").Scan(&after); err != nil {
		t.Fatalf("count findings after: %v", err)
	}
	if after != before {
		t.Errorf("%d saved finding(s) followed the rename, want %d", after, before)
	}
}

// A rule a saved run was produced under cannot be deleted from under it.
func TestRules_ARuleASavedRunUsedCannotBeDeleted(t *testing.T) {
	ctx := context.Background()
	db := newStore(t, store.SeedDemo)

	_, err := db.DB().ExecContext(ctx,
		`DELETE FROM check_rule WHERE profile_id = ? AND code = ?`, profile1, domain.RuleNoJitter)
	if err == nil {
		t.Fatal("a rule a saved run points at was deleted")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "foreign key") {
		t.Errorf("the delete failed for the wrong reason: %v", err)
	}
}

// --- helpers ---------------------------------------------------------------

func corpusOf(t *testing.T, db *store.SQLite) (domain.RuleSet, domain.CheckSettings) {
	t.Helper()
	ctx := context.Background()
	rules, err := db.ListRules(ctx, profile1, false)
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	settings, err := db.ListSettings(ctx, profile1)
	if err != nil {
		t.Fatalf("list settings: %v", err)
	}
	return domain.NewRuleSet(rules), domain.CheckSettingsFrom(settings)
}

func mustDate(t *testing.T, s string) domain.Date {
	t.Helper()
	d, err := domain.ParseDate(s)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", s, err)
	}
	return d
}

// snapshot renders every reference-seeded table, row by row and column by
// column, so "idempotent" can mean identical values rather than identical
// counts.
func snapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	for _, table := range []string{"check_rule", "analysis_setting", "client_default"} {
		rows, err := db.Query(`SELECT * FROM ` + table + ` ORDER BY id`) //nolint:gosec // a fixed literal list, not input
		if err != nil {
			t.Fatalf("read %s: %v", table, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatalf("columns of %s: %v", table, err)
		}
		for rows.Next() {
			cells := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range cells {
				ptrs[i] = &cells[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				t.Fatalf("scan %s: %v", table, err)
			}
			b.WriteString(table)
			for i, c := range cells {
				b.WriteString("|")
				b.WriteString(cols[i])
				b.WriteString("=")
				b.WriteString(valueText(c))
			}
			b.WriteString("\n")
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatalf("read %s: %v", table, err)
		}
		rows.Close()
	}
	return b.String()
}

func valueText(v any) string {
	switch t := v.(type) {
	case nil:
		return "<null>"
	case []byte:
		return string(t)
	case string:
		return t
	default:
		return strings.TrimSpace(strings.Join(strings.Fields(sprint(t)), " "))
	}
}

func sprint(v any) string {
	switch t := v.(type) {
	case int64:
		return itoa64(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return "?"
	}
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}
