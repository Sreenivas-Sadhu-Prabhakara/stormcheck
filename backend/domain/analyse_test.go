package domain

import (
	"reflect"
	"strings"
	"testing"
)

// The worked example.
//
// Four hops, and every figure below is worked out by hand in the comment beside
// it. This is the same file db/seed/demo.sql stores as DEMO-0001 and the same
// one explainer/index.html walks through, so if the arithmetic here moves, the
// page and the sample stop agreeing with the program and this test says so.
func workedExample() string {
	return chainFile(
		"gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full",
		"  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%",
		"    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none",
		"    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full",
	)
}

func TestAnalyse_WorkedExampleSpans(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())

	tests := []struct {
		hop      string
		attempts Millis // attempts × timeout
		waits    Millis // the waits between attempts, added up
		span     Millis
		delays   []Millis
	}{
		// 3 × 30.000s = 90.000s, waits 0.500s + 1.000s = 1.500s, span 91.500s
		{"gateway", 90000, 1500, 91500, []Millis{500, 1000}},
		// 3 × 8.000s = 24.000s, waits 0.100s + 0.200s = 0.300s, span 24.300s
		{"checkout", 24000, 300, 24300, []Millis{100, 200}},
		// 3 × 5.000s = 15.000s, waits 0.200s + 0.400s = 0.600s, span 15.600s
		{"payments", 15000, 600, 15600, []Millis{200, 400}},
		// 2 × 2.000s = 4.000s, one wait of 0.050s, span 4.050s
		{"ledger", 4000, 50, 4050, []Millis{50}},
	}
	for _, tc := range tests {
		n := nodeNamed(t, rep, tc.hop)
		if !n.SpanKnown {
			t.Errorf("%s: span unknown", tc.hop)
			continue
		}
		if n.AttemptsTotalMillis != tc.attempts {
			t.Errorf("%s: attempts × timeout = %s, want %s", tc.hop,
				FormatMillis(n.AttemptsTotalMillis), FormatMillis(tc.attempts))
		}
		if n.RetryDelayMillis != tc.waits {
			t.Errorf("%s: waits = %s, want %s", tc.hop,
				FormatMillis(n.RetryDelayMillis), FormatMillis(tc.waits))
		}
		if n.SpanMillis != tc.span {
			t.Errorf("%s: span = %s, want %s", tc.hop, FormatMillis(n.SpanMillis), FormatMillis(tc.span))
		}
		if !reflect.DeepEqual(n.Delays, tc.delays) {
			t.Errorf("%s: delays = %v, want %v", tc.hop, n.Delays, tc.delays)
		}
	}
}

func TestAnalyse_WorkedExampleDemandAndHeadroom(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())

	// checkout calls payments (15.600s) and ledger (4.050s): 19.650s in total,
	// inside a timeout of 8.000s. Headroom 8.000 − 19.650 = −11.650s.
	checkout := nodeNamed(t, rep, "checkout")
	if !checkout.DemandKnown || checkout.DemandMillis != 19650 {
		t.Errorf("checkout demand = %s (known %v), want 19.650s",
			FormatMillis(checkout.DemandMillis), checkout.DemandKnown)
	}
	if !checkout.HeadroomKnown || checkout.HeadroomMillis != -11650 {
		t.Errorf("checkout headroom = %s, want -11.650s", FormatMillis(checkout.HeadroomMillis))
	}

	// gateway calls checkout (24.300s) inside 30.000s: 5.700s to spare.
	gateway := nodeNamed(t, rep, "gateway")
	if gateway.DemandMillis != 24300 || gateway.HeadroomMillis != 5700 {
		t.Errorf("gateway demand %s headroom %s, want 24.300s and 5.700s",
			FormatMillis(gateway.DemandMillis), FormatMillis(gateway.HeadroomMillis))
	}

	// A leaf calls nothing. Its demand is zero and known, not unknown.
	payments := nodeNamed(t, rep, "payments")
	if !payments.DemandKnown || payments.DemandMillis != 0 {
		t.Errorf("a leaf's demand is %s (known %v), want 0.000s and known",
			FormatMillis(payments.DemandMillis), payments.DemandKnown)
	}
}

// The two headline figures, and the second one the amendment makes
// non-optional: a ceiling with no budget, and a lower one with the budget the
// file declares. 3 × 3 × 3 is 27.00×; 3 × 1.20 × 3 is 10.80×.
func TestAnalyse_WorkedExampleHeadlineFigures(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())

	if !rep.WorstSpanKnown || rep.WorstSpanMillis != 91500 {
		t.Errorf("worst-case span = %s, want 91.500s", FormatMillis(rep.WorstSpanMillis))
	}
	if rep.LeafCeilingBP != 270000 {
		t.Errorf("leaf ceiling = %s, want 27.00×", FormatTimes(rep.LeafCeilingBP))
	}
	if rep.LeafCeilingPath != "gateway > checkout > payments" {
		t.Errorf("leaf ceiling path = %q", rep.LeafCeilingPath)
	}
	if !rep.BudgetDeclared {
		t.Fatal("the file declares a budget and the report says it does not")
	}
	if rep.BudgetedCeilingBP != 108000 {
		t.Errorf("budgeted ceiling = %s, want 10.80×", FormatTimes(rep.BudgetedCeilingBP))
	}
	if rep.BudgetedCeilingPath != "gateway > checkout > payments" {
		t.Errorf("budgeted ceiling path = %q", rep.BudgetedCeilingPath)
	}
	if rep.CeilingClamped {
		t.Error("the ceiling was reported as clamped and it is nowhere near the clamp")
	}
}

func TestAnalyse_WorkedExampleFindings(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())

	want := []struct {
		code string
		line int
	}{
		{RuleCapNeverUsed, 1},
		{RuleNoBudget, 1},
		{RuleCapNeverUsed, 2},
		{RuleDeadlineInverted, 2},
		{RuleCapNeverUsed, 3},
		{RuleChildOutlives, 3},
		{RuleNoJitter, 3},
		{RuleNoBudget, 3},
		{RuleCapNeverUsed, 4},
		{RuleNoBudget, 4},
	}
	if len(rep.Findings) != len(want) {
		t.Fatalf("got %d finding(s) %v, want %d", len(rep.Findings), hitsOf(rep), len(want))
	}
	for i, w := range want {
		got := rep.Findings[i]
		if got.RuleCode != w.code || got.Line != w.line {
			t.Errorf("finding %d is %s on line %d, want %s on line %d",
				i+1, got.RuleCode, got.Line, w.code, w.line)
		}
		if got.FindingNo != i+1 {
			t.Errorf("finding %d is numbered %d", i+1, got.FindingNo)
		}
	}

	// The flagship finding names both sides of the comparison, in the units the
	// rest of the report uses.
	inverted := findingAt(t, rep, RuleDeadlineInverted, 2)
	for _, want := range []string{"8.000s", "19.650s", "11.650s"} {
		if !strings.Contains(inverted.Detail, want) {
			t.Errorf("the inversion finding does not mention %s: %q", want, inverted.Detail)
		}
	}
	if inverted.HopPath != "gateway > checkout" {
		t.Errorf("the inversion finding is anchored to %q", inverted.HopPath)
	}
	if !strings.HasPrefix(inverted.Excerpt, "checkout") {
		t.Errorf("the inversion finding quotes %q, not the line it is on", inverted.Excerpt)
	}

	// And the one on the other side of the same edge, anchored to the child.
	outlives := findingAt(t, rep, RuleChildOutlives, 3)
	for _, want := range []string{"15.600s", "8.000s", "checkout"} {
		if !strings.Contains(outlives.Detail, want) {
			t.Errorf("the child-outlives finding does not mention %s: %q", want, outlives.Detail)
		}
	}
}

// Every finding carries what it does NOT settle, all the way through. A finding
// that travels without it invites a reader to believe it settles more than it
// does.
func TestAnalyse_EveryFindingCarriesWhatItLeavesOpen(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	if len(rep.Findings) == 0 {
		t.Fatal("no findings to check")
	}
	for _, f := range rep.Findings {
		if strings.TrimSpace(f.LeavesOpen) == "" {
			t.Errorf("%s on line %d carries nothing under 'leaves open'", f.RuleCode, f.Line)
		}
		if strings.TrimSpace(f.RuleTitle) == "" {
			t.Errorf("%s on line %d carries no rule wording", f.RuleCode, f.Line)
		}
	}
}

// A clean file produces nothing at all. Without this the whole suite could pass
// on a checker that reports everything.
func TestAnalyse_ACleanFileProducesNoFindings(t *testing.T) {
	src := chainFile(
		"edge      timeout=20s attempts=2 base=200ms factor=2 jitter=full  budget=envoy:10%",
		"  catalog timeout=6s  attempts=2 base=100ms factor=2 jitter=equal budget=grpc:10%",
	)
	rep := Analyse(src, "clean.chain", testRules(t), testSettings())
	if len(rep.Findings) != 0 {
		t.Fatalf("a clean file produced %v", hitsOf(rep))
	}
	// 2 × 20.000s + 0.200s = 40.200s.
	if rep.WorstSpanMillis != 40200 {
		t.Errorf("worst-case span = %s, want 40.200s", FormatMillis(rep.WorstSpanMillis))
	}
	// 2 × 2 = 4.00×; with two 10% budgets, 1.10 × 1.10 = 1.21×.
	if rep.LeafCeilingBP != 40000 {
		t.Errorf("ceiling = %s, want 4.00×", FormatTimes(rep.LeafCeilingBP))
	}
	if rep.BudgetedCeilingBP != 12100 {
		t.Errorf("budgeted ceiling = %s, want 1.21×", FormatTimes(rep.BudgetedCeilingBP))
	}
}

// One fixture per rule, so no rule can be added and left unexercised, and so a
// rule that stops firing is caught by the rule it belongs to rather than by a
// count somewhere.
func TestAnalyse_OneFixturePerRule(t *testing.T) {
	tests := []struct {
		code string
		src  string
		line int
	}{
		{RuleNoFields, chainFile("payments"), 1},
		{RuleBareField, chainFile("payments timeout=5s retries"), 1},
		{RuleUnknownKey, chainFile("payments timeout=5s retries=3"), 1},
		{RuleDuplicateKey, chainFile("payments timeout=5s timeout=9s"), 1},
		{RuleBadDuration, chainFile("payments timeout=5"), 1},
		{RuleBadNumber, chainFile("payments timeout=5s attempts=many"), 1},
		{RuleIndent, chainFile("  payments timeout=5s"), 1},
		{RuleNoTimeout, chainFile("payments attempts=3"), 1},
		{RuleDeadlineInverted, chainFile("a timeout=1s", "  b timeout=2s"), 1},
		{RuleChildOutlives, chainFile("a timeout=1s", "  b timeout=2s"), 2},
		{RuleZeroHeadroom, chainFile("a timeout=2s", "  b timeout=2s"), 1},
		{RuleCapBelowBase, chainFile("a timeout=30s attempts=2 base=1s cap=500ms"), 1},
		{RuleNoBudget, chainFile("a timeout=30s attempts=3", "  b timeout=1s attempts=3"), 1},
		{RuleNoJitter, chainFile("a timeout=30s attempts=2 base=1s jitter=none"), 1},
		{RuleFactorFlat, chainFile("a timeout=30s attempts=3 base=1s factor=1"), 1},
		{RuleCapNeverUsed, chainFile("a timeout=30s attempts=2 base=100ms cap=10s"), 1},
	}
	seen := map[string]bool{}
	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			rep := Analyse(tc.src, "fixture.chain", testRules(t), testSettings())
			if countOf(rep, tc.code) == 0 {
				t.Fatalf("this fixture produced %v, want a %s", hitsOf(rep), tc.code)
			}
			if tc.line > 0 {
				findingAt(t, rep, tc.code, tc.line)
			}
		})
		seen[tc.code] = true
	}
	for _, code := range AllRuleCodes() {
		if !seen[code] {
			t.Errorf("%s is in AllRuleCodes and has no fixture here", code)
		}
	}
}

// The rule book governs the checker. A code with no active row reports nothing,
// which is what makes switching a rule off in the interface mean something.
func TestAnalyse_ARetiredRuleReportsNothing(t *testing.T) {
	full := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	if countOf(full, RuleDeadlineInverted) == 0 {
		t.Fatal("the fixture stopped producing the rule this test retires")
	}

	var rules []Rule
	for _, code := range AllRuleCodes() {
		rules = append(rules, Rule{Code: code, Title: "t", Tier: 1, LeavesOpen: "o",
			Active: code != RuleDeadlineInverted, Source: SourceSeed})
	}
	reduced := Analyse(workedExample(), "checkout.chain", NewRuleSet(rules), testSettings())
	if countOf(reduced, RuleDeadlineInverted) != 0 {
		t.Errorf("a retired rule still produced %d finding(s)", countOf(reduced, RuleDeadlineInverted))
	}
	if countOf(reduced, RuleChildOutlives) == 0 {
		t.Error("retiring one rule silenced another")
	}
}

// Nothing outside the rule book can ever appear in a report.
func TestAnalyse_NoFindingCarriesACodeOutsideTheRuleBook(t *testing.T) {
	known := map[string]bool{}
	for _, c := range AllRuleCodes() {
		known[c] = true
	}
	sources := []string{
		workedExample(),
		chainFile("payments"),
		chainFile("  a timeout=1s bogus=2 timeout=3s attempts=x", "    b"),
		chainFile("a timeout=1s attempts=4 base=1s factor=1 cap=1ms jitter=decorrelated"),
	}
	for _, src := range sources {
		rep := Analyse(src, "x.chain", testRules(t), testSettings())
		for _, f := range rep.Findings {
			if !known[f.RuleCode] {
				t.Errorf("the checker produced %q, which is not in AllRuleCodes", f.RuleCode)
			}
		}
	}
}

// Degenerate inputs render a neutral state, never a computed verdict.
func TestAnalyse_DegenerateInputs(t *testing.T) {
	t.Run("an empty file", func(t *testing.T) {
		rep := Analyse("", "empty.chain", testRules(t), testSettings())
		if !rep.Empty {
			t.Error("an empty file was not reported as empty")
		}
		if len(rep.Findings) != 0 || rep.WorstSpanKnown || rep.LeafCeilingBP != 0 {
			t.Errorf("an empty file produced findings or figures: %+v", hitsOf(rep))
		}
		if !strings.Contains(rep.Note, "nothing to add up") {
			t.Errorf("note = %q", rep.Note)
		}
	})

	t.Run("comments only", func(t *testing.T) {
		rep := Analyse("# nothing here\n\n", "comments.chain", testRules(t), testSettings())
		if !rep.Empty {
			t.Error("a file of comments was not reported as empty")
		}
	})

	t.Run("one hop and nothing under it", func(t *testing.T) {
		rep := Analyse(chainFile("only timeout=5s"), "one.chain", testRules(t), testSettings())
		if !rep.SingleHop {
			t.Error("a single hop was not reported as one")
		}
		if countOf(rep, RuleDeadlineInverted) != 0 || countOf(rep, RuleChildOutlives) != 0 {
			t.Errorf("a single hop produced a deadline finding: %v", hitsOf(rep))
		}
		if !strings.Contains(rep.Note, "no caller deadline") {
			t.Errorf("note = %q", rep.Note)
		}
	})

	t.Run("a hop with no timeout leaves its caller's demand unknown", func(t *testing.T) {
		rep := Analyse(chainFile("a timeout=1s", "  b attempts=3"), "unknown.chain",
			testRules(t), testSettings())
		a := nodeNamed(t, rep, "a")
		if a.DemandKnown {
			t.Error("the demand was computed although a hop under it names no timeout")
		}
		if a.HeadroomKnown {
			t.Error("headroom was computed from a demand that is not known")
		}
		if countOf(rep, RuleDeadlineInverted) != 0 {
			t.Error("an inversion was reported against a demand nobody could compute")
		}
		if countOf(rep, RuleNoTimeout) != 1 {
			t.Errorf("the missing timeout produced %d finding(s), want 1", countOf(rep, RuleNoTimeout))
		}
		// And the working says so rather than printing a zero.
		for _, term := range a.Terms {
			if term.Label == "what it calls" && term.Value != "—" {
				t.Errorf("the working shows %q for an unknown demand", term.Value)
			}
		}
	})

	t.Run("a file larger than the settings allow", func(t *testing.T) {
		settings := CheckSettingsFrom([]Setting{{Key: SettingMaxFileBytes, ValueInt: 20}})
		rep := Analyse(workedExample(), "big.chain", testRules(t), settings)
		if !rep.TooLarge {
			t.Fatal("a file over the limit was read anyway")
		}
		if len(rep.Findings) != 0 || rep.WorstSpanKnown {
			t.Error("a file that was not read produced findings or a span")
		}
		if !strings.Contains(rep.Note, "was not read") {
			t.Errorf("note = %q", rep.Note)
		}
	})
}

// Every branch of the backoff calculation, because a guard applied to one mode
// and not the others is worse than no guard: the flags then read as facts where
// they used to read as silence.
func TestAnalyse_BackoffUnderEveryJitterMode(t *testing.T) {
	tests := []struct {
		jitter string
		delays []Millis
		note   string
	}{
		// Unstated, none, full and equal all share one upper bound: jitter
		// lowers the average and leaves the worst case where it was.
		{"", []Millis{100, 200, 400}, "unstated"},
		{" jitter=none", []Millis{100, 200, 400}, "none"},
		{" jitter=full", []Millis{100, 200, 400}, "full"},
		{" jitter=equal", []Millis{100, 200, 400}, "equal"},
		// Decorrelated draws from a range held down only by the cap, so from
		// the first retry its longest possible wait IS the cap.
		{" jitter=decorrelated", []Millis{1000, 1000, 1000}, "decorrelated"},
	}
	for _, tc := range tests {
		t.Run(tc.note, func(t *testing.T) {
			src := chainFile("a timeout=30s attempts=4 base=100ms factor=2 cap=1s" + tc.jitter)
			rep := Analyse(src, "jitter.chain", testRules(t), testSettings())
			n := nodeNamed(t, rep, "a")
			if !reflect.DeepEqual(n.Delays, tc.delays) {
				t.Errorf("delays = %v, want %v", n.Delays, tc.delays)
			}
		})
	}
}

// The cap holds every wait down, in every mode, and a wait that hit it is not
// silently shown as the uncapped figure.
func TestAnalyse_TheCapHoldsEveryWaitDown(t *testing.T) {
	src := chainFile("a timeout=60s attempts=6 base=1s factor=10 cap=4s jitter=full")
	rep := Analyse(src, "cap.chain", testRules(t), testSettings())
	n := nodeNamed(t, rep, "a")
	want := []Millis{1000, 4000, 4000, 4000, 4000}
	if !reflect.DeepEqual(n.Delays, want) {
		t.Fatalf("delays = %v, want %v", n.Delays, want)
	}
	if n.RetryDelayMillis != 17000 {
		t.Errorf("waits add up to %s, want 17.000s", FormatMillis(n.RetryDelayMillis))
	}
}

// A fractional factor is carried in hundredths and rounded UP at every step, so
// the wait printed is never shorter than the wait the arithmetic gives.
func TestAnalyse_AFractionalFactorRoundsUp(t *testing.T) {
	// 100ms, then 150, then 225, then 337.5 which is rounded up to 338.
	src := chainFile("a timeout=60s attempts=5 base=100ms factor=1.5 jitter=full")
	rep := Analyse(src, "frac.chain", testRules(t), testSettings())
	n := nodeNamed(t, rep, "a")
	want := []Millis{100, 150, 225, 338}
	if !reflect.DeepEqual(n.Delays, want) {
		t.Fatalf("delays = %v, want %v", n.Delays, want)
	}
}

// SC-FACTOR-FLAT must describe the waits the report itself prints.
//
// A factor BELOW one does not hold every wait at the base: it shrinks them. A
// finding that said otherwise would be contradicted by the working three lines
// under it in the same report, so every wait the detail names is checked against
// n.Delays here.
func TestAnalyse_AFactorBelowOneShrinksTheWaitsAndTheFindingSaysSo(t *testing.T) {
	tests := []struct {
		name   string
		line   string
		delays []Millis
		want   []string
		absent []string
	}{
		{
			// 4s, then half of it, then half again.
			name:   "half",
			line:   "a timeout=60s attempts=4 base=4s factor=0.5 jitter=full",
			delays: []Millis{4000, 2000, 1000},
			want:   []string{"factor is 0.5", "4.000s, 2.000s, 1.000s", "shrinks"},
			absent: []string{"all 3 waits are 4.000s", "never grows"},
		},
		{
			// A factor of nought drops the wait to nothing after the first.
			name:   "zero",
			line:   "b timeout=60s attempts=3 base=4s factor=0 jitter=full",
			delays: []Millis{4000, 0},
			want:   []string{"factor is 0", "4.000s, 0.000s", "shrinks"},
			absent: []string{"all 2 waits are 4.000s"},
		},
		{
			// Exactly one IS flat, and keeps the wording that says so.
			name:   "one",
			line:   "c timeout=60s attempts=4 base=4s factor=1 jitter=full",
			delays: []Millis{4000, 4000, 4000},
			want:   []string{"factor is 1", "all 3 waits are 4.000s", "never grows"},
			absent: []string{"shrinks"},
		},
		{
			// Held flat by a cap below the base rather than by the factor. The
			// detail is built from the delays, so it says flat here too.
			name:   "cappedFlat",
			line:   "d timeout=60s attempts=4 base=4s factor=0.5 cap=1s jitter=full",
			delays: []Millis{1000, 1000, 1000},
			want:   []string{"all 3 waits are 1.000s"},
			absent: []string{"4.000s"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rep := Analyse(chainFile(tc.line), "flat.chain", testRules(t), testSettings())
			n := nodeNamed(t, rep, tc.line[:1])
			if !reflect.DeepEqual(n.Delays, tc.delays) {
				t.Fatalf("delays = %v, want %v", n.Delays, tc.delays)
			}
			f := findingAt(t, rep, RuleFactorFlat, 1)
			for _, w := range tc.want {
				if !strings.Contains(f.Detail, w) {
					t.Errorf("detail %q does not mention %q", f.Detail, w)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(f.Detail, a) {
					t.Errorf("detail %q still says %q, which the waits %v contradict", f.Detail, a, n.Delays)
				}
			}
			// Whatever the detail names, the working must agree: every duration
			// quoted in it is one the report actually computed.
			if strings.Contains(f.Detail, "shrinks") {
				for _, d := range n.Delays {
					if !strings.Contains(f.Detail, FormatMillis(d)) {
						t.Errorf("detail %q omits the wait %s", f.Detail, FormatMillis(d))
					}
				}
			}
		})
	}
}

// A hop with more waits than the detail can list has the cut marked, rather than
// a shortened list shown as if it were the whole one.
func TestAnalyse_AShrinkingBackoffWithManyWaitsIsMarkedAsCut(t *testing.T) {
	rep := Analyse(chainFile("a timeout=60s attempts=12 base=8s factor=0.5 jitter=full"),
		"long.chain", testRules(t), testSettings())
	f := findingAt(t, rep, RuleFactorFlat, 1)
	if !strings.Contains(f.Detail, "…") {
		t.Errorf("detail %q lists no cut mark", f.Detail)
	}
	n := nodeNamed(t, rep, "a")
	last := FormatMillis(n.Delays[len(n.Delays)-1])
	if !strings.Contains(f.Detail, last) {
		t.Errorf("detail %q does not name the last wait %s", f.Detail, last)
	}
}

// A budget can only lower a figure. Declaring a 500% budget on a hop that makes
// two attempts does not make it make six.
func TestAnalyse_ABudgetNeverRaisesTheCeiling(t *testing.T) {
	src := chainFile("a timeout=30s attempts=2 budget=envoy:500%")
	rep := Analyse(src, "wide.chain", testRules(t), testSettings())
	if rep.LeafCeilingBP != 20000 {
		t.Errorf("ceiling = %s, want 2.00×", FormatTimes(rep.LeafCeilingBP))
	}
	if rep.BudgetedCeilingBP != 20000 {
		t.Errorf("budgeted ceiling = %s, want 2.00×: a budget wider than the attempts changes nothing",
			FormatTimes(rep.BudgetedCeilingBP))
	}
}

// With no budget anywhere there is no second line, and the report says why
// rather than printing the first figure on its own.
func TestAnalyse_WithNoBudgetThereIsNoSecondFigure(t *testing.T) {
	src := chainFile("a timeout=30s attempts=3", "  b timeout=1s attempts=3")
	rep := Analyse(src, "nobudget.chain", testRules(t), testSettings())
	if rep.BudgetDeclared {
		t.Fatal("a budget was reported where none is declared")
	}
	if rep.BudgetedCeilingBP != 0 {
		t.Errorf("budgeted ceiling = %s, want nothing at all", FormatTimes(rep.BudgetedCeilingBP))
	}
	text := rep.SummaryText()
	if !strings.Contains(text, NoBudgetNote) {
		t.Errorf("the summary does not explain the missing second figure:\n%s", text)
	}
	if !strings.Contains(text, CeilingLabel) {
		t.Errorf("the ceiling was printed without the words it is always shown under:\n%s", text)
	}
}

// The words the three headline figures are shown under are fixed, and the one
// word this app must never use is absent.
func TestAnalyse_TheSummaryNamesWhatEachFigureIs(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	text := rep.SummaryText()
	for _, want := range []string{SpanLabel, CeilingLabel, BudgetedLabel, "91.500s", "27.00×", "10.80×"} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary does not carry %q:\n%s", want, text)
		}
	}
	full := rep.Text(TextOptions{Verbose: true})
	for _, banned := range []string{"latency", "predict", "smart", "detects"} {
		if strings.Contains(strings.ToLower(full), banned) {
			t.Errorf("the report uses the word %q", banned)
		}
	}
}

// The command line's first line per finding is the shape an editor and a shell
// pipeline already understand.
func TestReportText_OneGreppableLinePerFinding(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	text := rep.Text(TextOptions{Verbose: false})
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "checkout.chain:") {
			n++
		}
	}
	if n != len(rep.Findings) {
		t.Errorf("got %d anchored line(s) for %d finding(s)", n, len(rep.Findings))
	}
	if !strings.Contains(text, "checkout.chain:2: deadline") {
		t.Errorf("the anchored line is not filename:line: tier ...\n%s", text)
	}
}

// The working is printed with the terms, not only the result: a figure a reader
// cannot redo is a figure they have to take on trust.
func TestReportText_TheWorkingShowsEveryTerm(t *testing.T) {
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	working := rep.WorkingText()
	for _, want := range []string{
		"3 × 8.000s", "0.100s + 0.200s", "24.000s + 0.300s",
		"payments + ledger", "8.000s − 19.650s", "-11.650s",
	} {
		if !strings.Contains(working, want) {
			t.Errorf("the working does not show %q:\n%s", want, working)
		}
	}
}

func TestAnalyse_FindingsAreCutAtTheSettingsLimit(t *testing.T) {
	settings := CheckSettingsFrom([]Setting{{Key: SettingMaxFindings, ValueInt: 3}})
	rep := Analyse(workedExample(), "checkout.chain", testRules(t), settings)
	if len(rep.Findings) != 3 {
		t.Fatalf("got %d finding(s), want 3", len(rep.Findings))
	}
	if !rep.Truncated || rep.TruncatedAt != 3 {
		t.Error("the list was cut short and the report does not say so")
	}
	if !strings.Contains(rep.Text(TextOptions{}), "not the whole list") {
		t.Error("the text does not say the list is incomplete")
	}
}

// An excerpt that was shortened says so, so a reader is never shown part of a
// line as if it were the whole one.
func TestAnalyse_AShortenedExcerptIsMarked(t *testing.T) {
	settings := CheckSettingsFrom([]Setting{{Key: SettingExcerptChars, ValueInt: 12}})
	rep := Analyse(chainFile("payments timeout=5s retries=3"), "e.chain", testRules(t), settings)
	f := findingAt(t, rep, RuleUnknownKey, 1)
	if f.Excerpt != "payments ti…" {
		t.Errorf("excerpt = %q, want a marked, shortened line", f.Excerpt)
	}
}

// The same file read twice gives the same report in the same order.
func TestAnalyse_IsDeterministic(t *testing.T) {
	a := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	b := Analyse(workedExample(), "checkout.chain", testRules(t), testSettings())
	if !reflect.DeepEqual(hitsOf(a), hitsOf(b)) {
		t.Errorf("two runs gave %v and %v", hitsOf(a), hitsOf(b))
	}
}

func TestCheckSettingsFrom_MissingKeysFallBackAndSaySo(t *testing.T) {
	s := CheckSettingsFrom([]Setting{{Key: SettingMaxHops, ValueInt: 7}})
	if s.MaxHops != 7 {
		t.Errorf("MaxHops = %d, want 7", s.MaxHops)
	}
	if s.ResolvedFromStore() != 1 {
		t.Errorf("%d setting(s) came from the store, want 1", s.ResolvedFromStore())
	}
	if !s.Missing(SettingMaxFindings) {
		t.Error("a missing key was not reported as missing")
	}
	if s.Missing(SettingMaxHops) {
		t.Error("a present key was reported as missing")
	}
	if s.MaxFindings != fallbackMaxFindings {
		t.Errorf("MaxFindings = %d, want the fallback %d", s.MaxFindings, fallbackMaxFindings)
	}
}

func TestCodesOfIsStable(t *testing.T) {
	rep := Analyse(workedExample(), "x.chain", testRules(t), testSettings())
	if len(codesOf(rep)) != len(rep.Findings) {
		t.Error("codesOf dropped a finding")
	}
}
