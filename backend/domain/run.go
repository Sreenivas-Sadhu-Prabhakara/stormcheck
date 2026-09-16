package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// SampleReferencePrefix marks a saved run as made up.
//
// db/seed/demo.sql gives every run it inserts this prefix, and the interface
// shows a SAMPLE marker on any run whose reference carries it. That only means
// anything while both directions hold: a made-up run must always carry it, and
// a real one must never be able to. RunInput.Validate enforces the second half,
// so a run somebody saved themselves can never be shown back to them as
// fiction. The first half is checked against the live demo seed by
// scripts/verify.sh.
//
// The Flutter side declares the same string in app/lib/domain/models.dart, and
// the gate fails if the two disagree.
const SampleReferencePrefix = "DEMO-"

// MaxChainBytes is the largest chain file that may be stored with a saved run.
// The column carries the same bound.
const MaxChainBytes = 400_000

// RunInput is a run somebody asked to keep: the file that was read, kept
// verbatim, and what they called it.
//
// The file text is stored because a report without the bytes it was made from
// cannot be re-derived, and a figure nobody can re-derive is a figure that has
// to be taken on trust.
type RunInput struct {
	Reference string
	Title     string
	Filename  string
	RunDate   Date
	Source    string
}

// Validate checks a run against the bounds the columns carry, plus the rules no
// column can express.
func (in RunInput) Validate() FieldErrors {
	errs := FieldErrors{}

	if n := utf8.RuneCountInString(in.Reference); n < 1 || n > 40 {
		errs.Add("reference", "reference must be between 1 and 40 characters")
	}
	// The sample marker is reserved. Without this, a real chain saved as
	// DEMO-CHECKOUT is accepted and then shown back under a SAMPLE badge, which
	// is a false statement about somebody's own work.
	if strings.HasPrefix(strings.ToUpper(in.Reference), SampleReferencePrefix) {
		errs.Add("reference", "reference cannot start with "+SampleReferencePrefix+
			", which marks the sample data this app ships with")
	}
	if n := utf8.RuneCountInString(in.Title); n < 1 || n > 120 {
		errs.Add("title", "title must be between 1 and 120 characters")
	}
	if n := utf8.RuneCountInString(in.Filename); n < 1 || n > 200 {
		errs.Add("filename", "filename must be between 1 and 200 characters")
	}
	if in.RunDate.IsZero() {
		errs.Add("runDate", "the date the chain was read, as YYYY-MM-DD")
	}
	if len(in.Source) < 1 {
		errs.Add("source", "the chain file itself is required, so the run can be re-derived from it")
	}
	if len(in.Source) > MaxChainBytes {
		errs.Add("source", "the chain file is larger than this app stores")
	}
	return errs
}

// Run is a saved run: what was read, and what the reading produced.
//
// The figures are a snapshot. Editing a rule changes what the NEXT run says,
// never what an old one said, which is why the finding rows carry the rule's
// wording rather than joining to it at read time.
type Run struct {
	ID              int64
	Reference       string
	Title           string
	Filename        string
	RunDate         Date
	Source          string
	LineCount       int
	HopCount        int
	FindingCount    int
	WorstSpanMillis Millis
	WorstSpanKnown  bool
	LeafCeilingBP   int64
	LeafCeilingPath string
	BudgetedBP      int64
	BudgetDeclared  bool
	Provenance      Source
	CreatedAt       time.Time
	// Findings is populated by GetRun and left empty by ListRuns.
	Findings []Finding
}

// IsSample reports whether this run came from the demo seed.
func (r Run) IsSample() bool {
	return strings.HasPrefix(strings.ToUpper(r.Reference), SampleReferencePrefix)
}
