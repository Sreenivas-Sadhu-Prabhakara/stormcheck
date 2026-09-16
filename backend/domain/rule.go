package domain

import (
	"sort"
	"time"
	"unicode/utf8"
)

// Source records where a row's current values came from. It is the whole of the
// reference-seed merge rule: the seed updates rows that are still 'seed' and
// never touches rows that are 'user', and any write through the app flips a row
// to 'user' permanently.
type Source string

const (
	// SourceSeed marks a row whose values are still the shipped defaults. The
	// reference seed may update it.
	SourceSeed Source = "seed"
	// SourceUser marks a row somebody has written to. The reference seed must
	// never touch it again.
	SourceUser Source = "user"
)

// Valid reports whether s is one of the two permitted values.
func (s Source) Valid() bool { return s == SourceSeed || s == SourceUser }

// IsDefault reports whether the row still carries shipped values. Every screen
// that shows a reference-seeded figure must show this, so a reader can tell an
// editable default from their own number at a glance.
func (s Source) IsDefault() bool { return s == SourceSeed }

// Tier is how serious a finding is. The scale has four steps and every one of
// them is something the arithmetic settles from the numbers in the file:
//
//	1  the numbers typed make a stated deadline unreachable
//	2  a setting that cannot do what it appears to do
//	3  a habit worth naming, which changes none of the figures
//	4  the line is not a well-formed hop
//
// The scale is deliberately not "how loudly some proxy will complain". That is
// a claim about software this program cannot see, cannot test offline, and
// which changes without notice.
type Tier int64

// Label renders the tier as the words the interface and the command line use.
func (t Tier) Label() string {
	switch t {
	case 1:
		return "deadline"
	case 2:
		return "setting"
	case 3:
		return "habit"
	case 4:
		return "syntax"
	default:
		return "outside the four-step scale"
	}
}

// InScale reports whether the tier is one of the four this app defines. A tier
// outside it is carried through as it stands rather than clamped: clamping
// somebody's typo to 4 would present it as a severity this app assigned.
func (t Tier) InScale() bool { return t >= 1 && t <= 4 }

// MinTier and MaxTier bound the four-step scale.
const (
	MinTier Tier = 1
	MaxTier Tier = 4
)

// The rule codes this app can report. Each one has a row in
// db/seed/reference.sql carrying its wording, its tier and what it leaves open,
// and a code with no active row in that table reports nothing at all: the rule
// book governs the checker, not the other way round.
const (
	// Tier 4 — the line is not a well-formed hop.
	RuleNoFields     = "SC-W-NO-FIELDS"
	RuleBareField    = "SC-W-BARE-FIELD"
	RuleUnknownKey   = "SC-W-UNKNOWN-KEY"
	RuleDuplicateKey = "SC-W-DUPLICATE-KEY"
	RuleBadDuration  = "SC-W-BAD-DURATION"
	RuleBadNumber    = "SC-W-BAD-NUMBER"
	RuleIndent       = "SC-W-INDENT"
	RuleNoTimeout    = "SC-W-NO-TIMEOUT"

	// Tier 1 — the numbers make a stated deadline unreachable.
	RuleDeadlineInverted = "SC-DEADLINE-INVERTED"
	RuleChildOutlives    = "SC-CHILD-OUTLIVES-CALLER"

	// Tier 2 — a setting that cannot do what it appears to do.
	RuleZeroHeadroom = "SC-ZERO-HEADROOM"
	RuleCapBelowBase = "SC-CAP-BELOW-BASE"
	RuleNoBudget     = "SC-RETRY-NO-BUDGET"

	// Tier 3 — worth naming, changes none of the figures.
	RuleNoJitter     = "SC-NO-JITTER"
	RuleFactorFlat   = "SC-FACTOR-FLAT"
	RuleCapNeverUsed = "SC-CAP-NEVER-BINDS"
)

// AllRuleCodes is every code the checker can emit, in the order the rule book
// lists them. A test asserts that the reference seed carries a row for each,
// and that the checker emits nothing outside this list.
func AllRuleCodes() []string {
	return []string{
		RuleNoFields, RuleBareField, RuleUnknownKey, RuleDuplicateKey,
		RuleBadDuration, RuleBadNumber, RuleIndent, RuleNoTimeout,
		RuleDeadlineInverted, RuleChildOutlives,
		RuleZeroHeadroom, RuleCapBelowBase, RuleNoBudget,
		RuleNoJitter, RuleFactorFlat, RuleCapNeverUsed,
	}
}

// Rule is one row of the rule book.
//
// Title is the requirement in plain words. LeavesOpen is the other half of the
// product and is not decoration: it says what the finding does NOT settle, so
// that a reader who acts on it knows where the arithmetic stops and their own
// knowledge of the system has to take over.
type Rule struct {
	ID         int64
	Code       string
	Title      string
	Tier       Tier
	Rationale  string
	LeavesOpen string
	Active     bool
	Source     Source
	UpdatedAt  time.Time
}

// RuleUpdate is an edit to one rule. Every field is replaced, so the caller
// sends the whole row back and there is no partial update to reason about. The
// code is not editable: it is the natural key saved reports point at.
type RuleUpdate struct {
	Title      string
	Tier       Tier
	Rationale  string
	LeavesOpen string
}

// Validate checks a rule edit against the same bounds the column constraints
// carry, so a rejection arrives as a 400 naming the field rather than as a
// driver error. The upper bound on the tier is checked here and not in the
// column, because it is a rule about a scale this app defines and the answer
// belongs in a message that names the field.
func (u RuleUpdate) Validate() FieldErrors {
	errs := FieldErrors{}
	// Rune counts, not byte counts: the column constraints use SQL length(),
	// which counts characters.
	if n := utf8.RuneCountInString(u.Title); n < 1 || n > 200 {
		errs.Add("title", "title must be between 1 and 200 characters")
	}
	if u.Tier < MinTier || u.Tier > MaxTier {
		errs.Add("tier", "tier must be 1, 2, 3 or 4")
	}
	if n := utf8.RuneCountInString(u.Rationale); n < 1 || n > 600 {
		errs.Add("rationale", "the reason must be between 1 and 600 characters")
	}
	if n := utf8.RuneCountInString(u.LeavesOpen); n < 1 || n > 600 {
		errs.Add("leavesOpen", "what the finding leaves open must be between 1 and 600 characters; "+
			"a finding with nothing written here claims to settle more than it does")
	}
	return errs
}

// RuleSet is the rule book as the checker reads it: the active rules, by code.
//
// A code that is not in here produces no finding. That is the whole point of
// keeping the corpus in the database and not in the Go source: switching a rule
// off in the interface stops the findings it explained on the very next run.
type RuleSet struct {
	byCode map[string]Rule
}

// NewRuleSet builds a rule set from the rows the store returned. Retired rows
// are dropped here, so a caller cannot forget to drop them.
func NewRuleSet(rules []Rule) RuleSet {
	byCode := make(map[string]Rule, len(rules))
	for _, r := range rules {
		if !r.Active {
			continue
		}
		byCode[r.Code] = r
	}
	return RuleSet{byCode: byCode}
}

// Lookup returns the rule for a code and whether it is in the book and active.
func (rs RuleSet) Lookup(code string) (Rule, bool) {
	r, ok := rs.byCode[code]
	return r, ok
}

// Has reports whether the checker should report this code at all.
func (rs RuleSet) Has(code string) bool {
	_, ok := rs.byCode[code]
	return ok
}

// Codes lists the active codes, sorted. Tests use it; so does the interface,
// when it says which rules a run was made under.
func (rs RuleSet) Codes() []string {
	out := make([]string, 0, len(rs.byCode))
	for code := range rs.byCode {
		out = append(out, code)
	}
	sort.Strings(out)
	return out
}

// Len is how many rules are in force.
func (rs RuleSet) Len() int { return len(rs.byCode) }
