// Command gendemo writes db/seed/demo.sql from the checker's own output.
//
// The findings in the demo seed are not typed out by hand. They are what
// backend/domain produces for the chain file stored beside them, and
// backend/store's TestDemoSeedIsWhatTheCheckerProduces re-derives them from the
// stored bytes on every run: if the checker changes and the seed does not, the
// suite goes red rather than the sample quietly becoming a fiction about what
// this app does.
//
// It is a development tool and is not part of the shipped binary.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
)

type sample struct {
	reference string
	title     string
	filename  string
	date      string
	body      string
}

func chainFile(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

var samples = []sample{
	{
		reference: "DEMO-0001",
		title:     "Sample: a made-up checkout chain",
		filename:  "checkout.chain",
		date:      "2026-01-12",
		body: chainFile(
			"gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full",
			"  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%",
			"    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none",
			"    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full",
		),
	},
	{
		reference: "DEMO-0002",
		title:     "Sample: the same shape with nothing wrong with it",
		filename:  "catalog.chain",
		date:      "2026-01-12",
		body: chainFile(
			"edge      timeout=20s attempts=2 base=200ms factor=2 jitter=full  budget=envoy:10%",
			"  catalog timeout=6s  attempts=2 base=100ms factor=2 jitter=equal budget=grpc:10%",
		),
	},
	{
		reference: "DEMO-0003",
		title:     "Sample: a chain file typed out in a hurry",
		filename:  "frontend.chain",
		date:      "2026-01-13",
		body: chainFile(
			"frontend  timeout=15s attempts=2",
			"  search  timeout=4s retries=3",
			"    index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none",
		),
	},
}

func sq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// sqlLines writes a chain file as its lines joined with char(10), so the line
// structure the report anchors to is in the data and cannot be rewritten by an
// editor tidying up this file.
func sqlLines(body string) string {
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	parts := make([]string, 0, len(lines))
	for _, l := range lines {
		parts = append(parts, sq(l))
	}
	return strings.Join(parts, " || char(10) ||\n       ") + " || char(10)"
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func main() {
	rules, settings := seedRuleSetAndSettings()

	var out strings.Builder
	out.WriteString(header)

	for _, s := range samples {
		rep := domain.Analyse(s.body, s.filename, rules, settings)
		fmt.Fprintf(&out, "-- %s: %d hop(s), %d finding(s), worst-case span %s, ceiling %s\n",
			s.reference, rep.HopCount, len(rep.Findings),
			domain.FormatMillis(rep.WorstSpanMillis), domain.FormatTimes(rep.LeafCeilingBP))
		fmt.Fprintf(&out, `INSERT INTO chain_run (profile_id, reference, title, filename, run_date, source_text,
                       line_count, hop_count, finding_count, worst_span_millis, worst_span_known,
                       leaf_ceiling_bp, leaf_ceiling_path, budgeted_bp, budget_declared, source)
VALUES (1, %s, %s, %s,
        %s,
        %s,
        %d, %d, %d, %d, %d,
        %d, %s, %d, %d, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

`,
			sq(s.reference), sq(s.title), sq(s.filename), sq(s.date), sqlLines(s.body),
			rep.LineCount, rep.HopCount, len(rep.Findings), int64(rep.WorstSpanMillis), b2i(rep.WorstSpanKnown),
			rep.LeafCeilingBP, sq(rep.LeafCeilingPath), rep.BudgetedCeilingBP, b2i(rep.BudgetDeclared))

		for _, f := range rep.Findings {
			fmt.Fprintf(&out, `INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, %d, %s, %d, %d,
       %s,
       %s,
       %s,
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = %s
   AND cr.profile_id = 1 AND cr.code = %s
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

`,
				f.FindingNo, sq(f.RuleCode), f.Line, int64(f.Tier),
				sq(f.HopPath), sq(f.Excerpt), sq(f.Detail),
				sq(s.reference), sq(f.RuleCode))
		}
	}

	if err := os.WriteFile("db/seed/demo.sql", []byte(out.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile("app/lib/data/demo_seed.dart", []byte(demoDart()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote db/seed/demo.sql and app/lib/data/demo_seed.dart for %d sample(s)\n", len(samples))
}

// dq quotes a value for Dart, escaping the characters a single-quoted Dart
// string treats specially. A newline is written as an escape rather than as a
// real line break, so the sample chain files stay one string literal each.
func dq(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "'", `\'`)
	s = strings.ReplaceAll(s, "$", `\$`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return "'" + s + "'"
}

// demoDart writes the same three sample chain files for the browser
// demonstration, which has no database to seed.
//
// Only the files are written out, never the findings: the demonstration runs
// the Dart checker over them exactly as the product runs the Go one, and
// test/data/seed_parity_test.dart asserts that what it produces is what
// db/seed/demo.sql stored. A copied list of findings would agree with itself
// and prove nothing.
func demoDart() string {
	var b strings.Builder
	b.WriteString(`/// The three sample chain files, as the browser demonstration carries them.
///
/// These are the files db/seed/demo.sql stores, and nothing else: the findings
/// are not copied here. The demonstration runs the same checker over them that
/// the product runs, and test/data/seed_parity_test.dart asserts that what it
/// produces is what the SQL stored — a copied list of findings would agree with
/// itself and prove nothing.
///
/// This file is generated along with db/seed/demo.sql. Change the samples in
/// internal/gendemo and run ` + "`go run ./internal/gendemo`" + ` from the repository root.
library;

/// One made-up chain file and what it is called.
class DemoSample {
  const DemoSample({
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.source,
  });

  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String source;
}

/// Every sample the demonstration shows. Each reference starts with the sample
/// marker, so nothing here can be mistaken for somebody's own work.
const List<DemoSample> demoSamples = <DemoSample>[
`)
	for _, s := range samples {
		fmt.Fprintf(&b, `  DemoSample(
    reference: %s,
    title: %s,
    filename: %s,
    runDate: %s,
    source: %s,
  ),
`, dq(s.reference), dq(s.title), dq(s.filename), dq(s.date), dq(s.body))
	}
	b.WriteString("];\n")
	return b.String()
}

const header = `-- Demo seed: three made-up chain files and the reports this app produced for
-- them, so a first run, a screenshot and the explainer's worked example have
-- something to show.
--
-- Applied ONLY when the server is started with --seed=demo, after the reference
-- seed. With no --seed=demo these tables stay empty.
--
-- Every row is self-evidently fictional: the references start with DEMO-, the
-- titles say Sample, and the interface keeps a SAMPLE marker up while any of
-- these rows are present. A demo row presented as real is a false claim.
--
-- These rows are source = 'user'. They stand for somebody's own files, not for
-- shipped defaults, so the reference seed never treats them as its own.
--
-- The findings below are not typed out by hand. They are what backend/domain's
-- checker produces for the chain file stored beside them, and
-- TestDemoSeedIsWhatTheCheckerProduces in backend/store re-derives them from the
-- stored bytes on every run: if the checker changes and this file does not, the
-- suite goes red rather than the sample quietly becoming a fiction about what
-- this app does.
--
-- Each finding's rule wording and its "leaves open" sentence are SELECTed out of
-- check_rule rather than repeated here, so the sample cannot disagree with the
-- rule book it was produced under.
--
-- This file is generated. Change the samples in internal/gendemo and run
--   go run ./internal/gendemo
-- from the repository root.

`
