package domain

import "testing"

// The tree a chain file describes is made by its indentation, so the first
// thing to establish is that the shape that comes out is the shape that was
// typed. Every figure below it is a sum over that shape.
func TestParseChain_IndentationMakesTheTree(t *testing.T) {
	src := chainFile(
		"# an entry point and two things under it",
		"gateway    timeout=30s",
		"  checkout timeout=8s",
		"    payments timeout=5s",
		"    ledger   timeout=2s",
		"  search   timeout=1s",
		"",
	)
	c := ParseChain(src, "tree.chain", testSettings())

	if len(c.Roots) != 1 {
		t.Fatalf("got %d entry point(s), want 1", len(c.Roots))
	}
	if len(c.Hops) != 5 {
		t.Fatalf("got %d hop(s), want 5", len(c.Hops))
	}
	root := c.Roots[0]
	if root.Name != "gateway" || len(root.Children) != 2 {
		t.Fatalf("the entry point is %q with %d child(ren), want gateway with 2", root.Name, len(root.Children))
	}
	checkout := root.Children[0]
	if checkout.Name != "checkout" || len(checkout.Children) != 2 {
		t.Fatalf("got %q with %d child(ren), want checkout with 2", checkout.Name, len(checkout.Children))
	}
	if got := checkout.Children[0].Path(); got != "gateway > checkout > payments" {
		t.Errorf("path = %q", got)
	}
	if got := root.Children[1].Name; got != "search" {
		t.Errorf("the second child of gateway is %q, want search", got)
	}
	if checkout.Children[0].Line != 4 {
		t.Errorf("payments is on line %d, want 4", checkout.Children[0].Line)
	}
	if len(c.Issues) != 0 {
		t.Errorf("a well-formed file produced %v", c.Issues)
	}
}

func TestParseChain_FieldsAreReadAsTyped(t *testing.T) {
	src := chainFile("api timeout=10s attempts=3 base=100ms factor=1.5 cap=2s jitter=full budget=envoy:20%")
	c := ParseChain(src, "fields.chain", testSettings())
	if len(c.Hops) != 1 {
		t.Fatalf("got %d hop(s), want 1", len(c.Hops))
	}
	h := c.Hops[0]
	if h.TimeoutMillis != 10000 {
		t.Errorf("timeout = %d, want 10000", h.TimeoutMillis)
	}
	if h.Attempts != 3 {
		t.Errorf("attempts = %d, want 3", h.Attempts)
	}
	if h.BaseMillis != 100 {
		t.Errorf("base = %d, want 100", h.BaseMillis)
	}
	if h.Factor != 150 {
		t.Errorf("factor = %d hundredths, want 150", h.Factor)
	}
	if h.CapMillis != 2000 {
		t.Errorf("cap = %d, want 2000", h.CapMillis)
	}
	if h.Jitter != JitterFull {
		t.Errorf("jitter = %q, want full", h.Jitter)
	}
	if h.Budget == nil || h.Budget.Kind != "envoy" || h.Budget.Percent != 20 {
		t.Fatalf("budget = %+v, want envoy 20%%", h.Budget)
	}
	if got := h.Budget.MultiplierBP(); got != 12000 {
		t.Errorf("a 20%% budget is %d basis points, want 12000 (1.20×)", got)
	}
	if len(c.Issues) != 0 {
		t.Errorf("a well-formed line produced %v", c.Issues)
	}
}

// One test per tier-4 code, because a parse problem that is quietly dropped is
// a report built on numbers nobody typed.
func TestParseChain_MalformedLines(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{"no fields at all", "payments", RuleNoFields},
		{"a field with no equals", "payments timeout=5s retries", RuleBareField},
		{"a key this app does not read", "payments timeout=5s retries=3", RuleUnknownKey},
		{"the same key twice", "payments timeout=5s timeout=9s", RuleDuplicateKey},
		{"a duration with no unit", "payments timeout=5", RuleBadDuration},
		{"a duration in an unknown unit", "payments timeout=5days", RuleBadDuration},
		{"attempts that is not a number", "payments timeout=5s attempts=many", RuleBadNumber},
		{"attempts below one", "payments timeout=5s attempts=0", RuleBadNumber},
		{"a factor with three decimals", "payments timeout=5s factor=1.005", RuleBadNumber},
		{"a jitter mode this app does not know", "payments timeout=5s jitter=sometimes", RuleBadNumber},
		{"a budget with no percent sign", "payments timeout=5s budget=envoy:20", RuleBadNumber},
		{"no timeout", "payments attempts=3", RuleNoTimeout},
		{"a line that begins with a key", "timeout=5s attempts=3", RuleNoFields},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := ParseChain(chainFile(tc.line), "bad.chain", testSettings())
			found := false
			for _, issue := range c.Issues {
				if issue.Code == tc.want {
					found = true
					if issue.Line != 1 {
						t.Errorf("%s reported on line %d, want 1", tc.want, issue.Line)
					}
				}
			}
			if !found {
				t.Fatalf("%q produced %v, want a %s", tc.line, c.Issues, tc.want)
			}
		})
	}
}

// A hop with no timeout is not given one. Every span that needs it is unknown,
// and an unknown span produces no deadline finding at all: a guessed number
// would be worse than an em-dash.
func TestParseChain_AHopWithNoTimeoutIsUnusable(t *testing.T) {
	c := ParseChain(chainFile("api attempts=3"), "no-timeout.chain", testSettings())
	if len(c.Hops) != 1 {
		t.Fatalf("got %d hop(s), want 1", len(c.Hops))
	}
	if c.Hops[0].Usable {
		t.Error("a hop with no timeout was marked usable")
	}
	if c.Hops[0].TimeoutMillis != 0 {
		t.Errorf("a hop with no timeout was given %d", c.Hops[0].TimeoutMillis)
	}
}

// A duplicate key keeps the first value. The point of reporting it is that the
// reader can see which one was used.
func TestParseChain_ADuplicateKeyKeepsTheFirstValue(t *testing.T) {
	c := ParseChain(chainFile("api timeout=5s timeout=9s"), "dup.chain", testSettings())
	if got := c.Hops[0].TimeoutMillis; got != 5000 {
		t.Errorf("timeout = %d, want the first value 5000", got)
	}
}

// A line indented under nothing is read as its own entry point and said so,
// rather than being attached to whatever happened to precede it.
func TestParseChain_AnOrphanIndentIsReported(t *testing.T) {
	c := ParseChain(chainFile("    payments timeout=5s"), "orphan.chain", testSettings())
	if len(c.Roots) != 1 {
		t.Fatalf("got %d entry point(s), want 1", len(c.Roots))
	}
	found := false
	for _, issue := range c.Issues {
		if issue.Code == RuleIndent {
			found = true
		}
	}
	if !found {
		t.Errorf("an indented first line produced %v, want a %s", c.Issues, RuleIndent)
	}
}

func TestParseChain_TabsAreReportedRatherThanResolved(t *testing.T) {
	src := "gateway timeout=30s\n\tapi timeout=5s\n"
	c := ParseChain(src, "tabs.chain", testSettings())
	found := false
	for _, issue := range c.Issues {
		if issue.Code == RuleIndent {
			found = true
		}
	}
	if !found {
		t.Errorf("a tab-indented line produced %v, want a %s", c.Issues, RuleIndent)
	}
}

func TestParseChain_CommentsAndBlankLinesAreNotHops(t *testing.T) {
	src := chainFile("# a comment", "", "   ", "gateway timeout=30s", "  # another", "  api timeout=5s")
	c := ParseChain(src, "comments.chain", testSettings())
	if len(c.Hops) != 2 {
		t.Fatalf("got %d hop(s), want 2", len(c.Hops))
	}
	if len(c.Issues) != 0 {
		t.Errorf("comments produced %v", c.Issues)
	}
}

// A file written on Windows reads the same as one written anywhere else. Line
// endings are not what this app is about, and reporting them would be noise.
func TestParseChain_CarriageReturnsAreNotAProblem(t *testing.T) {
	src := "gateway timeout=30s\r\n  api timeout=5s\r\n"
	c := ParseChain(src, "crlf.chain", testSettings())
	if len(c.Hops) != 2 {
		t.Fatalf("got %d hop(s), want 2", len(c.Hops))
	}
	if c.Hops[0].TimeoutMillis != 30000 {
		t.Errorf("timeout = %d, want 30000", c.Hops[0].TimeoutMillis)
	}
	if len(c.Issues) != 0 {
		t.Errorf("CRLF line endings produced %v", c.Issues)
	}
}

func TestParseChain_MoreHopsThanTheSettingsAllow(t *testing.T) {
	settings := CheckSettingsFrom([]Setting{{Key: SettingMaxHops, ValueInt: 3}})
	src := chainFile("a timeout=1s", "b timeout=1s", "c timeout=1s", "d timeout=1s")
	c := ParseChain(src, "many.chain", settings)
	if len(c.Hops) != 3 {
		t.Fatalf("got %d hop(s), want 3", len(c.Hops))
	}
	if !c.Truncated {
		t.Error("the file was cut short and the chain does not say so")
	}
}
