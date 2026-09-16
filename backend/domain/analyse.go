package domain

import (
	"fmt"
	"sort"
	"strings"
)

// The arithmetic, in full. Every figure below is a sum or a product of numbers
// that are on the screen, and each one is printed with the terms it came from
// so a reader can do it on paper.
//
// For a hop that allows T per attempt, makes A attempts in total, and waits
// d(1) … d(A-1) between them:
//
//	span      = A × T + d(1) + … + d(A-1)
//	d(1)      = base, d(k+1) = d(k) × factor, each one held down to the cap
//	demand    = the spans of everything this hop calls, added up
//	headroom  = T − demand
//	ceiling   = the attempts of every hop from the entry point to this one,
//	            multiplied together
//
// WHAT SPAN IS NOT. It is an upper bound assuming every attempt runs to its
// timeout. It is not a latency, not a prediction and not an estimate of
// anything: a request that succeeds first time takes whatever it takes, and
// nothing in this file knows what that is. The word "latency" does not appear
// in any output.
//
// WHAT THE CEILING IS NOT. It is the ceiling that holds when no retry budget
// and no circuit breaker is configured. Where a budget has been declared on a
// hop, a second and lower figure is computed beside it, and where none has been
// declared anywhere the report says so rather than printing the first figure on
// its own.

// Finding is one thing this app found, anchored to the line it is on.
//
// LeavesOpen is carried on every finding, copied from the rule book. A finding
// that says only what is wrong invites a reader to believe it settles more than
// it does, so the sentence that says what it does NOT settle travels with it
// everywhere: the command line, the API, the interface and a saved report.
type Finding struct {
	FindingNo  int
	RuleCode   string
	Line       int
	Tier       Tier
	HopPath    string
	Excerpt    string
	Detail     string
	RuleTitle  string
	LeavesOpen string
}

// Term is one line of a node's derivation: a label, the arithmetic written out,
// and the result.
type Term struct {
	Label   string
	Working string
	Value   string
}

// NodeResult is one hop's figures and the working behind them.
type NodeResult struct {
	Hop *Hop

	AttemptsTotalMillis Millis
	Delays              []Millis
	RetryDelayMillis    Millis
	SpanMillis          Millis
	SpanKnown           bool

	DemandMillis Millis
	DemandKnown  bool

	HeadroomMillis Millis
	HeadroomKnown  bool

	CeilingBP   int64
	CeilingHit  bool
	BudgetedBP  int64
	BudgetedHit bool

	// SubtreeCeilingBP is the largest leaf ceiling reachable through this hop.
	SubtreeCeilingBP int64

	Terms []Term
}

// Report is everything one run produced.
type Report struct {
	Filename  string
	LineCount int
	HopCount  int

	Nodes    []NodeResult
	Findings []Finding

	// WorstSpanMillis is the largest entry-point span: the most wall time one
	// request can spend, assuming every attempt runs to its timeout.
	WorstSpanMillis Millis
	WorstSpanKnown  bool

	// LeafCeilingBP is the largest root-to-leaf attempt product, in basis
	// points, and LeafCeilingPath names the leaf it belongs to.
	LeafCeilingBP   int64
	LeafCeilingPath string
	CeilingClamped  bool

	// BudgetedCeilingBP is the same product with every declared retry budget
	// applied, and BudgetedCeilingPath names the leaf it belongs to. The two
	// leaves need not be the same one, so each figure names its own: reporting
	// the second under the first's path would be a figure attached to a path it
	// was not computed for. Both are meaningful only when BudgetDeclared is true.
	BudgetedCeilingBP   int64
	BudgetedCeilingPath string
	BudgetedClamped     bool
	BudgetDeclared      bool

	// Neutral states. A report that could not be computed says so instead of
	// printing a figure that would read as a verdict.
	Empty     bool
	SingleHop bool
	Note      string

	Truncated   bool
	TruncatedAt int
	HopsDropped bool

	TooLarge   bool
	SizeBytes  int
	LimitBytes int

	RulesInForce int
}

// SpanLabel, CeilingLabel and BudgetedLabel are the words the three headline
// figures are always shown under. They are constants so that the command line,
// the API, the interface and both pages cannot describe the same number
// differently.
const (
	SpanLabel     = "upper bound assuming every attempt runs to its timeout"
	CeilingLabel  = "ceiling with no retry budget or circuit breaker configured"
	BudgetedLabel = "sustained ceiling with the retry budgets declared in this file"
	NoBudgetNote  = "no retry budget is declared on any hop in this file, so there is no second, lower figure to print"
)

// Analyse reads a chain file and reports on it.
//
// It takes the rule book and the settings, and nothing else. It never reads the
// defaults corpus: every number below comes from the text passed in.
func Analyse(src, filename string, rules RuleSet, settings CheckSettings) Report {
	rep := Report{Filename: filename, RulesInForce: rules.Len()}

	rep.SizeBytes = len(src)
	rep.LimitBytes = settings.MaxFileBytes
	if len(src) > settings.MaxFileBytes {
		// A file nothing read is not a clean file. Saying so is the only honest
		// answer, so the report carries no findings and no figures at all.
		rep.TooLarge = true
		rep.Note = fmt.Sprintf("this file is %d bytes and the limit is %d, so it was not read", rep.SizeBytes, rep.LimitBytes)
		return rep
	}

	chain := ParseChain(src, filename, settings)
	rep.LineCount = len(chain.Lines)
	rep.HopCount = len(chain.Hops)
	rep.HopsDropped = chain.Truncated

	if len(chain.Hops) == 0 {
		rep.Empty = true
		rep.Note = "no hop lines were read from this file, so there is nothing to add up"
		rep.Findings = issueFindings(chain, rules, settings, nil)
		renumber(rep.Findings)
		return rep
	}

	results := computeNodes(chain)
	rep.Nodes = results

	byHop := make(map[*Hop]*NodeResult, len(results))
	for i := range results {
		byHop[results[i].Hop] = &results[i]
	}

	// The headline figures.
	rep.WorstSpanKnown = true
	for _, root := range chain.Roots {
		n := byHop[root]
		if !n.SpanKnown {
			rep.WorstSpanKnown = false
			continue
		}
		if n.SpanMillis > rep.WorstSpanMillis {
			rep.WorstSpanMillis = n.SpanMillis
		}
	}
	for i := range results {
		n := &results[i]
		if !n.Hop.IsLeaf() {
			continue
		}
		if n.CeilingBP > rep.LeafCeilingBP {
			rep.LeafCeilingBP = n.CeilingBP
			rep.LeafCeilingPath = n.Hop.Path()
			rep.CeilingClamped = n.CeilingHit
		}
		if n.BudgetedBP > rep.BudgetedCeilingBP {
			rep.BudgetedCeilingBP = n.BudgetedBP
			rep.BudgetedCeilingPath = n.Hop.Path()
			rep.BudgetedClamped = n.BudgetedHit
		}
		if n.Hop.Budget != nil {
			rep.BudgetDeclared = true
		}
	}
	for _, h := range chain.Hops {
		if h.Budget != nil {
			rep.BudgetDeclared = true
		}
	}
	if !rep.BudgetDeclared {
		rep.BudgetedCeilingBP = 0
		rep.BudgetedCeilingPath = ""
		rep.BudgetedClamped = false
	}

	if len(chain.Hops) == 1 {
		rep.SingleHop = true
		rep.Note = "this file names one hop and nothing under it, so there is no caller deadline that could expire first"
	}

	rep.Findings = issueFindings(chain, rules, settings, results)

	// The findings are ordered by where they are in the file, then by code, so
	// two runs of the same file produce the same report in the same order.
	sort.SliceStable(rep.Findings, func(i, j int) bool {
		if rep.Findings[i].Line != rep.Findings[j].Line {
			return rep.Findings[i].Line < rep.Findings[j].Line
		}
		return rep.Findings[i].RuleCode < rep.Findings[j].RuleCode
	})
	if settings.MaxFindings > 0 && len(rep.Findings) > settings.MaxFindings {
		rep.Truncated = true
		rep.TruncatedAt = settings.MaxFindings
		rep.Findings = rep.Findings[:settings.MaxFindings]
	}
	renumber(rep.Findings)
	return rep
}

func renumber(findings []Finding) {
	for i := range findings {
		findings[i].FindingNo = i + 1
	}
}

// Count is how many findings the report carries.
func (r Report) Count() int { return len(r.Findings) }

// CountTier is how many findings carry a given tier.
func (r Report) CountTier(t Tier) int {
	n := 0
	for _, f := range r.Findings {
		if f.Tier == t {
			n++
		}
	}
	return n
}

// computeNodes walks the tree and works out every hop's figures.
//
// The walk is depth-first and a hop's demand is the sum of its children's
// spans, so the function that computes a span is the function that computes the
// spans it is built from — the recursion is the point. A hop's own span depends
// on its own timeout and attempts and on nothing below it, because its caller
// cuts it off at that timeout whatever is happening underneath; that is exactly
// why a demand larger than the timeout is worth reporting rather than absorbing.
func computeNodes(chain *Chain) []NodeResult {
	out := make([]NodeResult, 0, len(chain.Hops))
	index := make(map[*Hop]int, len(chain.Hops))
	for _, h := range chain.Hops {
		index[h] = len(out)
		out = append(out, NodeResult{Hop: h})
	}

	// Own figures first: they need nothing from anywhere else.
	for i := range out {
		h := out[i].Hop
		out[i].Delays = backoffDelays(h)
		for _, d := range out[i].Delays {
			out[i].RetryDelayMillis += d
		}
		if h.Usable {
			out[i].AttemptsTotalMillis = Millis(int64(h.Attempts) * int64(h.TimeoutMillis))
			out[i].SpanMillis = out[i].AttemptsTotalMillis + out[i].RetryDelayMillis
			out[i].SpanKnown = true
		}
	}

	// Demand and headroom: one level down, which is all a timeout governs.
	for i := range out {
		h := out[i].Hop
		if len(h.Children) == 0 {
			out[i].DemandKnown = true
			continue
		}
		known := true
		var total Millis
		for _, c := range h.Children {
			cn := &out[index[c]]
			if !cn.SpanKnown {
				known = false
				continue
			}
			total += cn.SpanMillis
		}
		out[i].DemandKnown = known
		if known {
			out[i].DemandMillis = total
			if h.Usable {
				out[i].HeadroomMillis = h.TimeoutMillis - total
				out[i].HeadroomKnown = true
			}
		}
	}

	// The path products, root downwards.
	for _, root := range chain.Roots {
		walkCeiling(root, OneTimes, OneTimes, out, index)
	}

	// The largest leaf ceiling reachable through each hop, leaves upwards.
	for i := len(out) - 1; i >= 0; i-- {
		h := out[i].Hop
		if len(h.Children) == 0 {
			out[i].SubtreeCeilingBP = out[i].CeilingBP
			continue
		}
		best := int64(0)
		for _, c := range h.Children {
			if v := out[index[c]].SubtreeCeilingBP; v > best {
				best = v
			}
		}
		out[i].SubtreeCeilingBP = best
	}

	for i := range out {
		out[i].Terms = derivation(&out[i])
	}
	return out
}

func walkCeiling(h *Hop, ceiling, budgeted int64, out []NodeResult, index map[*Hop]int) {
	attemptBP := int64(h.Attempts) * OneTimes
	c, hit := MultiplyTimes(ceiling, attemptBP)

	effective := attemptBP
	if h.Budget != nil {
		// A budget can only lower the figure. Declaring a 500% budget on a hop
		// that makes two attempts does not make it make six.
		if m := h.Budget.MultiplierBP(); m < effective {
			effective = m
		}
	}
	// The clamp is carried, not dropped. A product that hit the largest
	// multiplier this app carries is not the product, and printing it as though
	// it were would be a ceiling smaller than the arithmetic gives — the one
	// direction a ceiling must never be wrong in.
	b, budgetHit := MultiplyTimes(budgeted, effective)

	i := index[h]
	out[i].CeilingBP = c
	out[i].CeilingHit = hit
	out[i].BudgetedBP = b
	out[i].BudgetedHit = budgetHit
	for _, child := range h.Children {
		walkCeiling(child, c, b, out, index)
	}
}

// backoffDelays is the wait before each retry, longest possible in every case.
//
// A hop making A attempts waits A−1 times. The first wait is the base; each one
// after it is the one before multiplied by the factor, rounded UP to the next
// whole millisecond; and every one of them is held down to the cap. Under
// decorrelated jitter the wait is drawn from a range bounded only by the cap, so
// from the first retry its longest possible value IS the cap — the one place a
// jitter mode changes an upper bound.
func backoffDelays(h *Hop) []Millis {
	if h.Attempts <= 1 {
		return nil
	}
	out := make([]Millis, 0, h.Attempts-1)
	raw := h.BaseMillis
	for k := 0; k < h.Attempts-1; k++ {
		if k > 0 {
			next := (int64(raw)*h.Factor + 99) / 100
			if next > int64(MaxMillis) {
				next = int64(MaxMillis)
			}
			raw = Millis(next)
		}
		d := raw
		if h.Jitter.UpperBoundIsCap() && h.CapMillis > 0 {
			d = h.CapMillis
		} else if h.CapMillis > 0 && d > h.CapMillis {
			d = h.CapMillis
		}
		out = append(out, d)
	}
	return out
}

// uncappedDelays is what the delays would be with the cap removed. It is used
// only to answer "does this cap ever bind", and never appears in a figure.
func uncappedDelays(h *Hop) []Millis {
	if h.Attempts <= 1 {
		return nil
	}
	out := make([]Millis, 0, h.Attempts-1)
	raw := h.BaseMillis
	for k := 0; k < h.Attempts-1; k++ {
		if k > 0 {
			next := (int64(raw)*h.Factor + 99) / 100
			if next > int64(MaxMillis) {
				next = int64(MaxMillis)
			}
			raw = Millis(next)
		}
		out = append(out, raw)
	}
	return out
}

// derivation writes out the working for one hop, one term per line.
func derivation(n *NodeResult) []Term {
	h := n.Hop
	var terms []Term
	if !h.Usable {
		return []Term{{
			Label:   "span",
			Working: "this hop names no timeout",
			Value:   "—",
		}}
	}
	terms = append(terms, Term{
		Label:   "attempts × timeout",
		Working: fmt.Sprintf("%d × %s", h.Attempts, FormatMillis(h.TimeoutMillis)),
		Value:   FormatMillis(n.AttemptsTotalMillis),
	})
	if len(n.Delays) > 0 {
		parts := make([]string, 0, len(n.Delays))
		for _, d := range n.Delays {
			parts = append(parts, FormatMillis(d))
		}
		terms = append(terms, Term{
			Label:   "waits between attempts",
			Working: strings.Join(parts, " + "),
			Value:   FormatMillis(n.RetryDelayMillis),
		})
	} else {
		terms = append(terms, Term{
			Label:   "waits between attempts",
			Working: "one attempt, so nothing is waited for",
			Value:   FormatMillis(0),
		})
	}
	terms = append(terms, Term{
		Label:   "span",
		Working: fmt.Sprintf("%s + %s", FormatMillis(n.AttemptsTotalMillis), FormatMillis(n.RetryDelayMillis)),
		Value:   FormatMillis(n.SpanMillis),
	})

	switch {
	case len(h.Children) == 0:
		terms = append(terms, Term{
			Label:   "what it calls",
			Working: "nothing under this hop",
			Value:   FormatMillis(0),
		})
	case !n.DemandKnown:
		terms = append(terms, Term{
			Label:   "what it calls",
			Working: "a hop under this one names no timeout",
			Value:   "—",
		})
	default:
		parts := make([]string, 0, len(h.Children))
		for _, c := range h.Children {
			parts = append(parts, c.Name)
		}
		terms = append(terms, Term{
			Label:   "what it calls",
			Working: strings.Join(parts, " + "),
			Value:   FormatMillis(n.DemandMillis),
		})
	}
	if n.HeadroomKnown {
		terms = append(terms, Term{
			Label:   "headroom in one attempt",
			Working: fmt.Sprintf("%s − %s", FormatMillis(h.TimeoutMillis), FormatMillis(n.DemandMillis)),
			Value:   FormatMillis(n.HeadroomMillis),
		})
	}
	terms = append(terms, Term{
		Label:   "ceiling to here",
		Working: "attempts of every hop from the entry point, multiplied",
		Value:   FormatTimes(n.CeilingBP),
	})
	return terms
}

// issueFindings turns everything found into findings, dropping any code the
// rule book does not carry or has retired.
func issueFindings(chain *Chain, rules RuleSet, settings CheckSettings, results []NodeResult) []Finding {
	var out []Finding
	add := func(code string, line int, path, raw, detail string) {
		rule, ok := rules.Lookup(code)
		if !ok {
			return
		}
		out = append(out, Finding{
			RuleCode:   code,
			Line:       line,
			Tier:       rule.Tier,
			HopPath:    path,
			Excerpt:    excerpt(raw, settings.ExcerptChars),
			Detail:     detail,
			RuleTitle:  rule.Title,
			LeavesOpen: rule.LeavesOpen,
		})
	}

	lineText := func(n int) string {
		if n >= 1 && n <= len(chain.Lines) {
			return strings.TrimSpace(chain.Lines[n-1])
		}
		return ""
	}
	pathOfLine := func(n int) string {
		for _, h := range chain.Hops {
			if h.Line == n {
				return h.Path()
			}
		}
		return ""
	}

	for _, issue := range chain.Issues {
		add(issue.Code, issue.Line, pathOfLine(issue.Line), lineText(issue.Line), issue.Detail)
	}

	byHop := make(map[*Hop]*NodeResult, len(results))
	for i := range results {
		byHop[results[i].Hop] = &results[i]
	}

	for i := range results {
		n := &results[i]
		h := n.Hop

		// Tier 1 — a stated deadline the numbers cannot meet.
		if h.Usable && n.DemandKnown && len(h.Children) > 0 {
			switch {
			case n.DemandMillis > h.TimeoutMillis:
				add(RuleDeadlineInverted, h.Line, h.Path(), h.Raw, fmt.Sprintf(
					"this hop allows %s for one attempt; the %d hop(s) it calls add up to %s, which is %s more",
					FormatMillis(h.TimeoutMillis), len(h.Children), FormatMillis(n.DemandMillis),
					FormatMillis(n.DemandMillis-h.TimeoutMillis)))
			case n.DemandMillis == h.TimeoutMillis:
				add(RuleZeroHeadroom, h.Line, h.Path(), h.Raw, fmt.Sprintf(
					"this hop allows %s for one attempt and the hops it calls add up to exactly that, so nothing is left for this hop's own work",
					FormatMillis(h.TimeoutMillis)))
			}
		}
		if h.Parent != nil && h.Usable && h.Parent.Usable {
			if n.SpanMillis > h.Parent.TimeoutMillis {
				add(RuleChildOutlives, h.Line, h.Path(), h.Raw, fmt.Sprintf(
					"one full run of this hop is up to %s (%d attempts of %s plus %s of waiting); its caller %q on line %d allows %s per attempt",
					FormatMillis(n.SpanMillis), h.Attempts, FormatMillis(h.TimeoutMillis),
					FormatMillis(n.RetryDelayMillis), h.Parent.Name, h.Parent.Line,
					FormatMillis(h.Parent.TimeoutMillis)))
			}
		}

		// Tier 2 — a setting that cannot do what it appears to do.
		if h.Attempts > 1 && h.CapMillis > 0 && h.BaseMillis > 0 && h.CapMillis < h.BaseMillis {
			add(RuleCapBelowBase, h.Line, h.Path(), h.Raw, fmt.Sprintf(
				"the cap %s is below the base %s, so every wait on this hop is %s and the factor %s changes nothing",
				FormatMillis(h.CapMillis), FormatMillis(h.BaseMillis), FormatMillis(h.CapMillis),
				FormatHundredths(h.Factor)))
		}
		if h.Attempts > 1 && h.Budget == nil && n.SubtreeCeilingBP >= settings.FanoutFlagBP {
			leaf := deepestLeaf(h, byHop)
			add(RuleNoBudget, h.Line, h.Path(), h.Raw, fmt.Sprintf(
				"this hop makes %d attempts and declares no retry budget; the path through it reaches %s at %q — %s",
				h.Attempts, FormatTimes(n.SubtreeCeilingBP), leaf, CeilingLabel))
		}

		// Tier 3 — worth naming, changes none of the figures.
		if h.Attempts > 1 && h.Jitter == JitterNone {
			add(RuleNoJitter, h.Line, h.Path(), h.Raw, fmt.Sprintf(
				"%d attempts with jitter=none: every caller that fails at the same moment waits the same %s and retries together",
				h.Attempts, FormatMillis(firstDelay(n))))
		}
		if h.Attempts > 2 && h.Factor <= 100 && h.BaseMillis > 0 {
			add(RuleFactorFlat, h.Line, h.Path(), h.Raw, factorFlatDetail(h, n))
		}
		if h.Attempts > 1 && h.CapMillis > 0 && !h.Jitter.UpperBoundIsCap() {
			if longest := longestUncapped(h); longest > 0 && longest < h.CapMillis {
				add(RuleCapNeverUsed, h.Line, h.Path(), h.Raw, fmt.Sprintf(
					"the longest wait this hop can reach in %d attempts is %s, which is below the cap %s, so the cap never applies",
					h.Attempts, FormatMillis(longest), FormatMillis(h.CapMillis)))
			}
		}
	}
	return out
}

// maxDelaysListed bounds how many waits factorFlatDetail writes out. A hop may
// declare up to MaxAttempts attempts, and a finding that prints 999 durations is
// a finding nobody reads.
const maxDelaysListed = 6

// factorFlatDetail says what a factor of one or less does to the waits.
//
// It is built from n.Delays — the very numbers the working under the findings
// prints — so the sentence and the arithmetic cannot disagree. That matters
// because a factor BELOW one does not hold the waits at the base: it shrinks
// them, and saying otherwise would contradict the derivation three lines down
// the same report. The cap and the jitter mode are already in n.Delays, so a
// backoff held flat by a cap is described as flat here too.
func factorFlatDetail(h *Hop, n *NodeResult) string {
	waits := n.Delays
	if len(waits) == 0 {
		return fmt.Sprintf("factor is %s, so the waits between attempts do not grow",
			FormatHundredths(h.Factor))
	}
	flat := true
	for _, d := range waits {
		if d != waits[0] {
			flat = false
			break
		}
	}
	if flat {
		return fmt.Sprintf("factor is %s, so all %d waits are %s and the backoff never grows",
			FormatHundredths(h.Factor), len(waits), FormatMillis(waits[0]))
	}
	return fmt.Sprintf("factor is %s, so no wait is longer than the one before it: %s — the backoff shrinks instead of growing",
		FormatHundredths(h.Factor), formatDelayList(waits, maxDelaysListed))
}

// formatDelayList writes the waits out, and marks a cut rather than showing a
// shortened list as if it were the whole one.
func formatDelayList(ds []Millis, limit int) string {
	parts := make([]string, 0, limit+1)
	if limit < 2 || len(ds) <= limit {
		for _, d := range ds {
			parts = append(parts, FormatMillis(d))
		}
		return strings.Join(parts, ", ")
	}
	for i := 0; i < limit-1; i++ {
		parts = append(parts, FormatMillis(ds[i]))
	}
	parts = append(parts, "…", FormatMillis(ds[len(ds)-1]))
	return strings.Join(parts, ", ")
}

func firstDelay(n *NodeResult) Millis {
	if len(n.Delays) == 0 {
		return 0
	}
	return n.Delays[0]
}

func longestUncapped(h *Hop) Millis {
	var longest Millis
	for _, d := range uncappedDelays(h) {
		if d > longest {
			longest = d
		}
	}
	return longest
}

// deepestLeaf names the leaf under h whose ceiling is the largest, which is the
// one the figure in the finding belongs to.
func deepestLeaf(h *Hop, byHop map[*Hop]*NodeResult) string {
	best := ""
	var bestBP int64 = -1
	var walk func(*Hop)
	walk = func(n *Hop) {
		if n.IsLeaf() {
			if r, ok := byHop[n]; ok && r.CeilingBP > bestBP {
				bestBP = r.CeilingBP
				best = n.Path()
			}
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(h)
	if best == "" {
		return h.Path()
	}
	return best
}

// excerpt quotes a line back, cut to the length the settings allow. A cut is
// marked, so a reader is never shown a shortened line as if it were the whole
// one.
func excerpt(s string, limit int) string {
	s = strings.TrimSpace(s)
	if limit <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	if limit <= 1 {
		return "…"
	}
	return string(runes[:limit-1]) + "…"
}
