package domain

import (
	"sort"
	"strings"
	"testing"
)

// mustDate parses a date or fails the test. It lives here rather than in
// date_test.go because several test files use it.
func mustDate(t *testing.T, s string) Date {
	t.Helper()
	d, err := ParseDate(s)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", s, err)
	}
	return d
}

// testRules is the rule book the tests run against.
//
// It is built from AllRuleCodes rather than typed out, so a code added to the
// checker without a row in the reference seed cannot pass the tests by being
// absent from a hand-written fixture too. The tiers mirror the seed; the
// wording does not, and no test asserts on it.
func testRules(t *testing.T) RuleSet {
	t.Helper()
	tiers := map[string]Tier{
		RuleNoFields: 4, RuleBareField: 4, RuleUnknownKey: 4, RuleDuplicateKey: 4,
		RuleBadDuration: 4, RuleBadNumber: 4, RuleIndent: 4, RuleNoTimeout: 4,
		RuleDeadlineInverted: 1, RuleChildOutlives: 1,
		RuleZeroHeadroom: 2, RuleCapBelowBase: 2, RuleNoBudget: 2,
		RuleNoJitter: 3, RuleFactorFlat: 3, RuleCapNeverUsed: 3,
	}
	rules := make([]Rule, 0, len(tiers))
	for _, code := range AllRuleCodes() {
		tier, ok := tiers[code]
		if !ok {
			t.Fatalf("AllRuleCodes lists %s and this fixture has no tier for it", code)
		}
		rules = append(rules, Rule{
			Code: code, Title: "test rule for " + code, Tier: tier,
			Rationale: "test", LeavesOpen: "test", Active: true, Source: SourceSeed,
		})
	}
	return NewRuleSet(rules)
}

// testSettings is the settings every test runs under, matching the values
// db/seed/reference.sql ships.
func testSettings() CheckSettings {
	return CheckSettingsFrom([]Setting{
		{Key: SettingMaxHops, ValueInt: 200},
		{Key: SettingMaxFindings, ValueInt: 500},
		{Key: SettingMaxFileBytes, ValueInt: 200000},
		{Key: SettingExcerptChars, ValueInt: 120},
		{Key: SettingFanoutFlagBP, ValueInt: 80000},
	})
}

// chain joins lines into a chain file.
func chainFile(lines ...string) string { return strings.Join(lines, "\n") + "\n" }

// codesOf lists the finding codes a report carries, with duplicates, sorted.
func codesOf(rep Report) []string {
	out := make([]string, 0, len(rep.Findings))
	for _, f := range rep.Findings {
		out = append(out, f.RuleCode)
	}
	sort.Strings(out)
	return out
}

// hitsOf renders a report's findings as code@line, for a failure message.
func hitsOf(rep Report) []string {
	out := make([]string, 0, len(rep.Findings))
	for _, f := range rep.Findings {
		out = append(out, f.RuleCode+"@"+itoa(f.Line))
	}
	return out
}

func itoa(n int) string {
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

// countOf is how many findings carry a code.
func countOf(rep Report, code string) int {
	n := 0
	for _, f := range rep.Findings {
		if f.RuleCode == code {
			n++
		}
	}
	return n
}

// findingAt returns the finding with a code on a line.
func findingAt(t *testing.T, rep Report, code string, line int) Finding {
	t.Helper()
	for _, f := range rep.Findings {
		if f.RuleCode == code && f.Line == line {
			return f
		}
	}
	t.Fatalf("no %s on line %d; the report carries %v", code, line, hitsOf(rep))
	return Finding{}
}

// nodeNamed returns the computed result for one hop by name.
func nodeNamed(t *testing.T, rep Report, name string) NodeResult {
	t.Helper()
	for _, n := range rep.Nodes {
		if n.Hop.Name == name {
			return n
		}
	}
	t.Fatalf("no hop named %q in the report", name)
	return NodeResult{}
}
