package domain

import (
	"fmt"
	"strings"
)

// TextOptions controls how much of a report is written out.
type TextOptions struct {
	// Verbose adds the rule's wording, what the finding leaves open, and the
	// per-hop working under each finding. The command line turns it on; a
	// caller that wants one line per finding turns it off.
	Verbose bool
	// NoWorking drops the per-hop derivation block, leaving the findings and
	// the headline figures.
	NoWorking bool
}

// Text renders a report the way a terminal shows it.
//
// The first line of every finding is filename:line: tier code detail, which is
// the shape an editor's error list and a shell pipeline already understand.
// Everything after it is indented, so `grep :` still gives one line per finding.
func (r Report) Text(opts TextOptions) string {
	var b strings.Builder

	if r.TooLarge {
		fmt.Fprintf(&b, "%s: not read — %s\n", r.Filename, r.Note)
		return b.String()
	}

	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%s:%d: %-8s %-24s %s\n", r.Filename, f.Line, f.Tier.Label(), f.RuleCode, f.Detail)
		if f.Excerpt != "" {
			fmt.Fprintf(&b, "        | %s\n", f.Excerpt)
		}
		if !opts.Verbose {
			continue
		}
		if f.HopPath != "" {
			fmt.Fprintf(&b, "        hop:         %s\n", f.HopPath)
		}
		fmt.Fprintf(&b, "        rule:        %s\n", f.RuleTitle)
		fmt.Fprintf(&b, "        leaves open: %s\n", f.LeavesOpen)
	}

	if r.Truncated {
		fmt.Fprintf(&b, "%s: this list stops at %d findings; it is not the whole list\n", r.Filename, r.TruncatedAt)
	}
	if r.HopsDropped {
		fmt.Fprintf(&b, "%s: this file names more hops than the %d this app reads, so the rest were not read\n",
			r.Filename, r.HopCount)
	}

	if r.Empty || r.SingleHop {
		fmt.Fprintf(&b, "%s: %s\n", r.Filename, r.Note)
	}
	if r.Empty {
		return b.String()
	}

	if !opts.NoWorking && opts.Verbose {
		b.WriteString(r.WorkingText())
	}
	b.WriteString(r.SummaryText())
	return b.String()
}

// WorkingText writes out every hop's arithmetic, one term per line.
func (r Report) WorkingText() string {
	var b strings.Builder
	b.WriteString("\n  how each hop was worked out\n")
	for i := range r.Nodes {
		n := &r.Nodes[i]
		fmt.Fprintf(&b, "    %s%s   (line %d)\n", strings.Repeat("  ", n.Hop.Depth), n.Hop.Name, n.Hop.Line)
		for _, t := range n.Terms {
			fmt.Fprintf(&b, "    %s  %-24s %-44s = %s\n",
				strings.Repeat("  ", n.Hop.Depth), t.Label, t.Working, t.Value)
		}
	}
	return b.String()
}

// SummaryText writes the headline figures, each under the words it is always
// shown with.
func (r Report) SummaryText() string {
	var b strings.Builder
	b.WriteString("\n  " + r.Filename + "\n")

	if r.WorstSpanKnown {
		fmt.Fprintf(&b, "    worst-case span   %s   (%s)\n", FormatMillis(r.WorstSpanMillis), SpanLabel)
	} else {
		fmt.Fprintf(&b, "    worst-case span   —   (a hop names no timeout, so nothing was added up for it)\n")
	}

	if r.LeafCeilingBP > 0 {
		fmt.Fprintf(&b, "    leaf fan-out      %s at %s   (%s)\n",
			FormatTimes(r.LeafCeilingBP), r.LeafCeilingPath, CeilingLabel)
		if r.CeilingClamped {
			fmt.Fprintf(&b, "                      that figure reached the largest multiplier this app carries and was held there\n")
		}
	}
	if r.BudgetDeclared {
		fmt.Fprintf(&b, "    with the budgets  %s at %s   (%s)\n",
			FormatTimes(r.BudgetedCeilingBP), r.BudgetedCeilingPath, BudgetedLabel)
		if r.BudgetedClamped {
			fmt.Fprintf(&b, "                      that figure reached the largest multiplier this app carries and was held there\n")
		}
	} else if r.LeafCeilingBP > OneTimes {
		fmt.Fprintf(&b, "    with the budgets  —   (%s)\n", NoBudgetNote)
	}

	fmt.Fprintf(&b, "    %d hop(s), %d finding(s), %d rule(s) in force\n", r.HopCount, len(r.Findings), r.RulesInForce)
	return b.String()
}
