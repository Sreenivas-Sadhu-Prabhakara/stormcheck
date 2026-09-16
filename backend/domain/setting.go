package domain

import (
	"time"
	"unicode/utf8"
)

// The settings the checker reads. Every one of them is a round number picked so
// a report stays readable and a hostile input cannot ask this program to do
// unbounded work. None of them is drawn from a source, none of them is a
// recommendation, and every screen that shows one labels it an editable default
// with no citation.
const (
	// SettingMaxHops caps how many hops one chain file may carry.
	SettingMaxHops = "max_hops"
	// SettingMaxFindings caps how many findings one report carries.
	SettingMaxFindings = "max_findings_per_report"
	// SettingMaxFileBytes caps the size of a file this app will read.
	SettingMaxFileBytes = "max_file_bytes"
	// SettingExcerptChars is how much of a hop line is quoted back in a finding.
	SettingExcerptChars = "excerpt_chars"
	// SettingFanoutFlagBP is the ceiling at or above which an unbudgeted retry
	// is reported, in basis points of a multiplier: 80000 is 8.00×.
	SettingFanoutFlagBP = "fanout_flag_basis_points"
)

// Setting is one operational setting. Like the rule book it is reference
// seeded, so it carries provenance.
type Setting struct {
	ID        int64
	Key       string
	Label     string
	Unit      string
	ValueInt  int64
	Source    Source
	UpdatedAt time.Time
}

// SettingUpdate is an edit to one setting's value.
type SettingUpdate struct {
	ValueInt int64
}

// Validate bounds a setting's value. The bounds are per key, because "1" is a
// sensible number of hops and a nonsensical fan-out threshold.
func (u SettingUpdate) Validate(key string) FieldErrors {
	errs := FieldErrors{}
	if u.ValueInt < 1 {
		errs.Add("valueInt", "this setting must be at least 1")
		return errs
	}
	switch key {
	case SettingMaxHops:
		if u.ValueInt > 10000 {
			errs.Add("valueInt", "at most 10000 hops")
		}
	case SettingMaxFindings:
		if u.ValueInt > 100000 {
			errs.Add("valueInt", "at most 100000 findings")
		}
	case SettingMaxFileBytes:
		if u.ValueInt > 50_000_000 {
			errs.Add("valueInt", "at most 50000000 bytes")
		}
	case SettingExcerptChars:
		if u.ValueInt > 2000 {
			errs.Add("valueInt", "at most 2000 characters")
		}
	case SettingFanoutFlagBP:
		if u.ValueInt < OneTimes {
			errs.Add("valueInt", "a fan-out threshold below 1.00× would report every hop; "+
				"10000 is 1.00× and 80000 is 8.00×")
		}
		if u.ValueInt > MaxTimesBP {
			errs.Add("valueInt", "that threshold is above the largest multiplier this app carries")
		}
	}
	return errs
}

// ValidateSettingLabel bounds the descriptive half of a setting row. It is
// separate from the value because the API only ever lets a value be edited; the
// label and unit are the seed's, and this exists so the store's own inserts are
// checked against the same bounds the columns carry.
func ValidateSettingLabel(label, unit string) FieldErrors {
	errs := FieldErrors{}
	if n := utf8.RuneCountInString(label); n < 1 || n > 120 {
		errs.Add("label", "label must be between 1 and 120 characters")
	}
	if n := utf8.RuneCountInString(unit); n < 1 || n > 24 {
		errs.Add("unit", "unit must be between 1 and 24 characters")
	}
	return errs
}

// CheckSettings is the settings the checker actually uses, resolved from the
// stored rows.
type CheckSettings struct {
	MaxHops       int
	MaxFindings   int
	MaxFileBytes  int
	ExcerptChars  int
	FanoutFlagBP  int64
	resolvedFrom  int
	missingLookup map[string]bool
}

// Fallback values, used only for a key the database does not carry.
//
// They are not a second copy of the defaults: db/seed/reference.sql is where the
// defaults live, and it is applied on every start. These exist so that a
// database somebody has emptied produces a readable report instead of a report
// capped at zero findings, and Resolved reports how many keys actually came from
// the database so a caller can say which happened.
const (
	fallbackMaxHops      = 200
	fallbackMaxFindings  = 500
	fallbackMaxFileBytes = 200_000
	fallbackExcerptChars = 120
	fallbackFanoutFlagBP = 8 * OneTimes
)

// CheckSettingsFrom resolves the stored rows into the values the checker needs.
// An unknown key is ignored and a missing one falls back, so a partially seeded
// database still produces a report rather than an error.
func CheckSettingsFrom(settings []Setting) CheckSettings {
	out := CheckSettings{
		MaxHops:       fallbackMaxHops,
		MaxFindings:   fallbackMaxFindings,
		MaxFileBytes:  fallbackMaxFileBytes,
		ExcerptChars:  fallbackExcerptChars,
		FanoutFlagBP:  fallbackFanoutFlagBP,
		missingLookup: map[string]bool{},
	}
	seen := map[string]bool{}
	for _, s := range settings {
		if s.ValueInt < 1 {
			continue
		}
		switch s.Key {
		case SettingMaxHops:
			out.MaxHops = int(s.ValueInt)
		case SettingMaxFindings:
			out.MaxFindings = int(s.ValueInt)
		case SettingMaxFileBytes:
			out.MaxFileBytes = int(s.ValueInt)
		case SettingExcerptChars:
			out.ExcerptChars = int(s.ValueInt)
		case SettingFanoutFlagBP:
			out.FanoutFlagBP = s.ValueInt
		default:
			continue
		}
		seen[s.Key] = true
	}
	for _, key := range []string{SettingMaxHops, SettingMaxFindings, SettingMaxFileBytes,
		SettingExcerptChars, SettingFanoutFlagBP} {
		if !seen[key] {
			out.missingLookup[key] = true
		}
	}
	out.resolvedFrom = len(seen)
	return out
}

// ResolvedFromStore is how many settings came out of the database rather than
// from a fallback.
func (s CheckSettings) ResolvedFromStore() int { return s.resolvedFrom }

// Missing reports whether a key was absent from the database and fell back.
func (s CheckSettings) Missing(key string) bool { return s.missingLookup[key] }
