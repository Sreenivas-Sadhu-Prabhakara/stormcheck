// Command genseed writes db/seed/reference.sql and
// app/lib/data/reference_seed.dart from the one list in corpus.go.
//
// The two files say the same thing to two different readers: the SQL is what a
// real install is seeded from, and the Dart is what the browser demonstration
// carries because it has no Go service to ask. Writing both from one source is
// what stops them drifting apart by transcription, and
// app/test/data/seed_parity_test.dart reads the SQL back and holds the Dart to
// it field by field so a hand edit to either is caught rather than shipped.
//
// It is a development tool and is not part of the shipped binary. Run it from
// the repository root:
//
//	go run ./internal/genseed
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
)

func main() {
	if err := os.WriteFile("db/seed/reference.sql", []byte(referenceSQL()), 0o644); err != nil {
		fail(err)
	}
	if err := os.WriteFile("app/lib/data/reference_seed.dart", []byte(referenceDart()), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("wrote db/seed/reference.sql and app/lib/data/reference_seed.dart: %d rule(s), %d setting(s), %d corpus row(s)\n",
		len(rules), len(settings), len(defaults))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "genseed:", err)
	os.Exit(1)
}

// sq quotes a value for SQL, doubling any single quote in it.
func sq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// dq quotes a value for Dart, escaping the three characters a single-quoted
// Dart string treats specially.
func dq(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "'", `\'`)
	s = strings.ReplaceAll(s, "$", `\$`)
	return "'" + s + "'"
}

func tierLabel(t int) string { return domain.Tier(t).Label() }

func referenceSQL() string {
	var b strings.Builder
	b.WriteString(sqlHeader)

	for _, r := range rules {
		fmt.Fprintf(&b, `INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, %s, %s, %d,
        %s,
        %s, 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

`, sq(r.code), sq(r.title), r.tier, sq(r.rationale), sq(r.leavesOpen))
	}

	for _, s := range settings {
		fmt.Fprintf(&b, `INSERT INTO analysis_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, %s, %s, %s, %d, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE analysis_setting.source = 'seed';

`, sq(s.key), sq(s.label), sq(s.unit), s.value)
	}

	for _, d := range defaults {
		fmt.Fprintf(&b, `INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, %s, %s, %s, %s,
        %s,
        %s,
        %s,
        %s, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

`, sq(d.code), sq(d.component), sq(d.setting), sq(d.value),
			sq(d.quote), sq(d.url), sq(verifiedOn), sq(d.note))
	}

	return b.String()
}

func referenceDart() string {
	var b strings.Builder
	b.WriteString(dartHeader)

	b.WriteString("/// The rule book as it ships.\nconst List<Rule> referenceRules = <Rule>[\n")
	for _, r := range rules {
		fmt.Fprintf(&b, `  Rule(
    code: %s,
    title: %s,
    tier: %d,
    tierLabel: %s,
    tierInScale: true,
    rationale: %s,
    leavesOpen: %s,
    active: true,
    source: Source.seed,
  ),
`, dq(r.code), dq(r.title), r.tier, dq(tierLabel(r.tier)), dq(r.rationale), dq(r.leavesOpen))
	}
	b.WriteString("];\n\n")

	b.WriteString("/// The checker's settings as they ship.\nconst List<Setting> referenceSettings = <Setting>[\n")
	for _, s := range settings {
		fmt.Fprintf(&b, `  Setting(
    key: %s,
    label: %s,
    unit: %s,
    valueInt: %d,
    source: Source.seed,
  ),
`, dq(s.key), dq(s.label), dq(s.unit), s.value)
	}
	b.WriteString("];\n\n")

	b.WriteString("/// The defaults corpus as it ships. Nothing in the arithmetic reads it.\nconst List<ClientDefault> referenceDefaults = <ClientDefault>[\n")
	for _, d := range defaults {
		fmt.Fprintf(&b, `  ClientDefault(
    code: %s,
    component: %s,
    settingName: %s,
    value: %s,
    docQuote: %s,
    docUrl: %s,
    verifiedOn: %s,
    note: %s,
    source: Source.seed,
  ),
`, dq(d.code), dq(d.component), dq(d.setting), dq(d.value),
			dq(d.quote), dq(d.url), dq(verifiedOn), dq(d.note))
	}
	b.WriteString("];\n")

	return b.String()
}

const sqlHeader = `-- Reference seed: the rule book, the checker's settings and the defaults corpus.
--
-- Applied on EVERY start, inside its own transaction, after all migrations.
--
-- The provenance rule, which every statement below follows exactly:
--
--   INSERT ... VALUES (..., 'seed')
--   ON CONFLICT (<natural key>) DO UPDATE
--      SET <value columns>
--    WHERE <table>.source = 'seed';
--
-- The WHERE clause is on the TARGET TABLE's source, not EXCLUDED.source. That is
-- what makes a row somebody edited untouchable: any write through the app sets
-- source = 'user', and this statement then never reaches it again.
--
-- The DO UPDATE SET list never assigns source, and never assigns updated_at or
-- active:
--   * source, because a 'seed' row must stay 'seed' and a 'user' row is not
--     reached at all;
--   * updated_at, because it records somebody's edits, and re-applying an
--     unchanged seed must leave every value identical (the idempotency gate
--     compares values row by row, not just counts);
--   * active, because a retired rule must stay retired. The seed must not switch
--     a rule back on that somebody switched off.
--
-- THE THREE TABLES ARE THREE DIFFERENT KINDS OF THING, AND THEY ARE LABELLED
-- DIFFERENTLY BECAUSE OF IT.
--
-- check_rule is this app's own judgment about what is worth reporting. It cites
-- nothing and claims to cite nothing: the wording says what the arithmetic found
-- and what it does not settle, and every row carries the second of those as well
-- as the first.
--
-- analysis_setting is five round numbers picked so a report stays readable and a
-- hostile input cannot ask this program to do unbounded work. They are drawn
-- from nothing at all and every screen labels them editable defaults with no
-- citation.
--
-- client_default is the only table here that quotes anybody. Every row carries
-- the sentence it came from, the page that sentence is on, and the day somebody
-- opened that page -- so it can be checked rather than believed. Nothing in the
-- arithmetic ever reads this table: see the comment on it in
-- db/migrations/0001_init.sql.
--
-- This file is generated. Change the lists in internal/genseed and run
--   go run ./internal/genseed
-- from the repository root.

`

const dartHeader = `/// The rule book, the checker's settings and the defaults corpus, as the
/// browser demonstration carries them.
///
/// This is a copy of db/seed/reference.sql. It exists because the demonstration
/// has no Go service to ask, and it is held to the SQL field by field by
/// test/data/seed_parity_test.dart: a copy that has drifted is a page saying
/// something about a chain file that the product does not say.
///
/// This file is generated along with db/seed/reference.sql. Change the lists in
/// internal/genseed and run ` + "`go run ./internal/genseed`" + ` from the repository
/// root.
library;

import '../domain/models.dart';

`
