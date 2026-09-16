package domain

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// A chain file is one hop per line, with indentation for who calls whom:
//
//	gateway      timeout=30s attempts=1
//	  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full
//	    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none
//	    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s budget=envoy:20%
//
// The first word is the hop's name. Everything after it is key=value. A line
// whose first non-space character is # is a comment, and a blank line is
// nothing at all.
//
// The format is this app's own and is typed by hand. Nothing here reads an
// nginx, Envoy or Istio configuration: the numbers in a report are the numbers
// somebody transcribed into this file, which is why every finding quotes the
// line it came from.

// JitterMode is how a delay is randomised before a retry.
type JitterMode string

const (
	// JitterUnstated is the zero value: the line said nothing about jitter.
	//
	// It is a separate mode from JitterNone on purpose. A hop that does not
	// mention jitter has not told this app whether it randomises its waits, and
	// reporting "no jitter" against it would be a claim about a configuration
	// nobody typed. For the upper bound the two are the same — jitter lowers the
	// average and leaves the worst case alone — so the arithmetic treats them
	// alike and only the rule about thundering herds tells them apart.
	JitterUnstated JitterMode = ""
	// JitterNone: the delay is exactly as computed, and the line says so. Every
	// caller that failed at the same moment retries at the same moment.
	JitterNone JitterMode = "none"
	// JitterFull: the delay is uniform in [0, computed]. This is AWS's "full
	// jitter" and the default in several clients.
	JitterFull JitterMode = "full"
	// JitterEqual: the delay is uniform in [computed/2, computed].
	JitterEqual JitterMode = "equal"
	// JitterDecorrelated: the delay is drawn from a range that grows from the
	// previous delay and is bounded only by the cap.
	JitterDecorrelated JitterMode = "decorrelated"
)

// Valid reports whether j is one of the four modes.
func (j JitterMode) Valid() bool {
	switch j {
	case JitterNone, JitterFull, JitterEqual, JitterDecorrelated:
		return true
	}
	return false
}

// UpperBoundIsCap reports whether this mode's longest possible delay is the cap
// rather than the computed delay.
//
// This is the one place jitter changes an upper bound. Full and equal jitter
// both draw from a range whose TOP is the computed delay, so they lower the
// average and leave the worst case exactly where it was. Decorrelated jitter
// draws from a range that grows off the previous delay and is held down only by
// the cap, so from the first retry its worst case is the cap. Treating all four
// alike would have understated the one that is different, and understating is
// the direction that reassures.
func (j JitterMode) UpperBoundIsCap() bool { return j == JitterDecorrelated }

// Budget is a retry budget somebody has declared on a hop: a ceiling on retries
// as a share of requests.
//
// Kind is a label and nothing more — it is recorded and shown so a reader knows
// which mechanism they meant, and it changes no arithmetic. Percent is what the
// arithmetic uses, and it is the number they typed. This app does not look up
// what any of those mechanisms defaults to; if the reader wants that, the
// defaults corpus carries it with the page it came from.
type Budget struct {
	Kind    string
	Percent int64
}

// MultiplierBP is the most one request can become under this budget, in basis
// points: 20% is 1.20×.
//
// A retry budget of 20% permits retries up to a fifth of the requests flowing
// through, so one request becomes at most 1.20 requests SUSTAINED. That is a
// different kind of statement from the unbudgeted ceiling, which is an
// instantaneous worst case, and every screen that prints this says so.
func (b Budget) MultiplierBP() int64 { return OneTimes + b.Percent*100 }

// MaxBudgetPercent bounds a declared budget. A budget above 1000% is not a
// budget.
const MaxBudgetPercent int64 = 1000

// MaxAttempts bounds the attempts on one hop. It is a bound on a typo, not a
// recommendation: nothing in this app suggests a number of attempts.
const MaxAttempts = 1000

// Hop is one node of the call tree, exactly as one line of the file states it.
type Hop struct {
	Name   string
	Line   int
	Indent int
	Depth  int
	Raw    string

	TimeoutMillis Millis
	Attempts      int
	BaseMillis    Millis
	Factor        int64 // hundredths: 200 is 2.00
	CapMillis     Millis
	Jitter        JitterMode
	Budget        *Budget

	// HasBackoff records whether the line said anything about backoff at all.
	// A hop with attempts and no backoff retries immediately, which is a
	// different thing from a hop with a zero base, and the report says which.
	HasBackoff bool

	// Usable is false when the line did not carry enough to compute with — in
	// practice, when it named no timeout. An unusable hop makes every span that
	// contains it unknown, and an unknown span is printed as an em-dash and
	// produces no finding about deadlines. A guessed number would be worse than
	// no number.
	Usable bool

	Parent   *Hop
	Children []*Hop
}

// Path is the hop's name with its callers in front of it, as the interface and
// the command line print it.
func (h *Hop) Path() string {
	var parts []string
	for n := h; n != nil; n = n.Parent {
		parts = append(parts, n.Name)
	}
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, " > ")
}

// IsLeaf reports whether nothing is called from this hop.
func (h *Hop) IsLeaf() bool { return len(h.Children) == 0 }

// Chain is a parsed chain file.
type Chain struct {
	Filename string
	Lines    []string
	Roots    []*Hop
	Hops     []*Hop // every hop, in file order
	// Issues are the tier-4 problems found while reading the file. They become
	// findings only for the codes the rule book still carries.
	Issues []ParseIssue
	// Truncated records that the file named more hops than the settings allow.
	Truncated bool
	HopLimit  int
}

// ParseIssue is one problem with one line, before any arithmetic is attempted.
type ParseIssue struct {
	Line   int
	Code   string
	Detail string
}

// ParseChain reads a chain file.
//
// It never returns an error: a file with unreadable lines is still a file worth
// reporting on, and every problem it found comes back as a ParseIssue anchored
// to the line it is on. What it will not do is guess — a hop whose timeout it
// could not read is marked unusable rather than given a number.
func ParseChain(src, filename string, settings CheckSettings) *Chain {
	c := &Chain{Filename: filename, HopLimit: settings.MaxHops}
	c.Lines = splitLines(src)

	// open holds the hop currently open at each indentation column, so a line's
	// parent is the nearest line above it with a strictly smaller indent.
	type open struct {
		indent int
		hop    *Hop
	}
	var stack []open

	for i, raw := range c.Lines {
		lineNo := i + 1
		trimmed := strings.TrimRight(raw, " \t\r")
		if strings.TrimSpace(trimmed) == "" {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(trimmed), "#") {
			continue
		}
		if len(c.Hops) >= settings.MaxHops {
			c.Truncated = true
			break
		}

		indent, body, tabbed := splitIndent(trimmed)
		if tabbed {
			// A tab is not a width, so a file that mixes tabs and spaces has no
			// single answer to "which hop is this under". It is read as one
			// column per tab and reported, rather than silently resolved.
			c.Issues = append(c.Issues, ParseIssue{Line: lineNo, Code: RuleIndent,
				Detail: "this line is indented with a tab; a tab has no fixed width, so read it as one column and use spaces instead"})
		}

		hop := &Hop{
			Line:     lineNo,
			Indent:   indent,
			Raw:      strings.TrimSpace(trimmed),
			Attempts: 1,
			Jitter:   JitterUnstated,
			Factor:   100,
		}

		fields := strings.Fields(body)
		if len(fields) == 0 {
			continue
		}
		hop.Name = fields[0]
		if strings.Contains(hop.Name, "=") {
			// The line began with a key=value and named no hop. Reading the key
			// as a name would produce a tree whose shape is wrong, so the line
			// is reported and dropped.
			c.Issues = append(c.Issues, ParseIssue{Line: lineNo, Code: RuleNoFields,
				Detail: fmt.Sprintf("this line begins with %q; a hop line begins with the hop's name", fields[0])})
			continue
		}
		if len(fields) == 1 {
			c.Issues = append(c.Issues, ParseIssue{Line: lineNo, Code: RuleNoFields,
				Detail: fmt.Sprintf("hop %q carries no settings at all; at least a timeout is needed to compute anything", hop.Name)})
		}

		parseHopFields(c, hop, fields[1:])
		if hop.TimeoutMillis <= 0 {
			hop.Usable = false
			c.Issues = append(c.Issues, ParseIssue{Line: lineNo, Code: RuleNoTimeout,
				Detail: fmt.Sprintf("hop %q names no timeout, so nothing below it can be added up", hop.Name)})
		} else {
			hop.Usable = true
		}

		// Attach it. The parent is the deepest open hop with a smaller indent.
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			if indent != 0 {
				c.Issues = append(c.Issues, ParseIssue{Line: lineNo, Code: RuleIndent,
					Detail: fmt.Sprintf("hop %q is indented %d column(s) but nothing above it is shallower, so it is read as a caller of its own", hop.Name, indent)})
			}
			hop.Depth = 0
			c.Roots = append(c.Roots, hop)
		} else {
			parent := stack[len(stack)-1].hop
			hop.Parent = parent
			hop.Depth = parent.Depth + 1
			parent.Children = append(parent.Children, hop)
		}
		stack = append(stack, open{indent: indent, hop: hop})
		c.Hops = append(c.Hops, hop)
	}

	sort.SliceStable(c.Issues, func(i, j int) bool { return c.Issues[i].Line < c.Issues[j].Line })
	return c
}

// hopKeys is every key a hop line may carry. Anything else is reported rather
// than ignored: a misspelled "attempt=3" that was quietly dropped would produce
// a report built on one attempt and say nothing about it.
var hopKeys = map[string]bool{
	"timeout": true, "attempts": true, "base": true,
	"factor": true, "cap": true, "jitter": true, "budget": true,
}

func parseHopFields(c *Chain, hop *Hop, fields []string) {
	seen := map[string]bool{}
	for _, field := range fields {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBareField,
				Detail: fmt.Sprintf("%q is not key=value, so nothing on this line was read from it", field)})
			continue
		}
		key = strings.ToLower(key)
		if !hopKeys[key] {
			c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleUnknownKey,
				Detail: fmt.Sprintf("%q is not a key this app reads; the keys are timeout, attempts, base, factor, cap, jitter and budget", key)})
			continue
		}
		if seen[key] {
			c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleDuplicateKey,
				Detail: fmt.Sprintf("%s appears more than once on this line; the first one was used and the rest were not", key)})
			continue
		}
		seen[key] = true

		switch key {
		case "timeout":
			ms, err := ParseMillis(value)
			if err != nil {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadDuration,
					Detail: "timeout: " + err.Error()})
				continue
			}
			hop.TimeoutMillis = ms
		case "base":
			ms, err := ParseMillis(value)
			if err != nil {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadDuration,
					Detail: "base: " + err.Error()})
				continue
			}
			hop.BaseMillis = ms
			hop.HasBackoff = true
		case "cap":
			ms, err := ParseMillis(value)
			if err != nil {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadDuration,
					Detail: "cap: " + err.Error()})
				continue
			}
			hop.CapMillis = ms
			hop.HasBackoff = true
		case "attempts":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadNumber,
					Detail: fmt.Sprintf("attempts is a whole number of total tries, 1 or more; got %q", value)})
				continue
			}
			if n > MaxAttempts {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadNumber,
					Detail: fmt.Sprintf("attempts above %d is not something this app carries; got %q", MaxAttempts, value)})
				continue
			}
			hop.Attempts = n
		case "factor":
			h, err := ParseHundredths(value)
			if err != nil {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadNumber,
					Detail: "factor: " + err.Error()})
				continue
			}
			hop.Factor = h
			hop.HasBackoff = true
		case "jitter":
			mode := JitterMode(strings.ToLower(value))
			if !mode.Valid() {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadNumber,
					Detail: fmt.Sprintf("jitter is none, full, equal or decorrelated; got %q", value)})
				continue
			}
			hop.Jitter = mode
			hop.HasBackoff = true
		case "budget":
			b, err := parseBudget(value)
			if err != nil {
				c.Issues = append(c.Issues, ParseIssue{Line: hop.Line, Code: RuleBadNumber,
					Detail: "budget: " + err.Error()})
				continue
			}
			hop.Budget = &b
		}
	}
}

// parseBudget reads "envoy:20%" or "20%".
//
// The kind before the colon is free text and is recorded as typed. This app has
// no table of what Envoy, gRPC or an AWS SDK do, and it must not appear to: the
// percentage is the reader's own statement about their own configuration.
func parseBudget(value string) (Budget, error) {
	kind, pct, hasKind := strings.Cut(value, ":")
	if !hasKind {
		pct = kind
		kind = "declared"
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "declared"
	}
	if len(kind) > 40 {
		return Budget{}, fmt.Errorf("the name before the colon is longer than 40 characters")
	}
	pct = strings.TrimSpace(pct)
	if !strings.HasSuffix(pct, "%") {
		return Budget{}, fmt.Errorf("a budget is a percentage, as in envoy:20%%; got %q", value)
	}
	digits := strings.TrimSuffix(pct, "%")
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n < 0 {
		return Budget{}, fmt.Errorf("a budget is a whole percentage, as in envoy:20%%; got %q", value)
	}
	if n > MaxBudgetPercent {
		return Budget{}, fmt.Errorf("a budget above %d%% is not something this app carries; got %q", MaxBudgetPercent, value)
	}
	return Budget{Kind: kind, Percent: n}, nil
}

// splitIndent counts the leading indentation in columns and returns the rest of
// the line. A tab counts as one column and is reported by the caller.
func splitIndent(s string) (indent int, body string, tabbed bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		if s[i] == '\t' {
			tabbed = true
		}
		i++
		indent++
	}
	return indent, s[i:], tabbed
}

// splitLines splits on LF and drops one trailing CR per line, so a file written
// on Windows reads the same as one written anywhere else. A chain file is a
// file somebody typed, and the line endings are not what this app is about.
func splitLines(src string) []string {
	if src == "" {
		return nil
	}
	body := strings.TrimSuffix(src, "\n")
	out := strings.Split(body, "\n")
	for i, l := range out {
		out[i] = strings.TrimSuffix(l, "\r")
	}
	return out
}
