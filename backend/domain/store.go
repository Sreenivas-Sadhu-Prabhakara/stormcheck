package domain

import "context"

// Store is everything this app needs from persistence, declared here and
// implemented in backend/store. The dependency points inward: this package
// never sees the implementation, so the arithmetic above can be tested with no
// database at all.
//
// Every method takes a context and a profile id first. The profile id is always
// passed, even though one person runs one copy, because every query filters on
// it and every foreign key is composite on it — a single-column reference to a
// parent row does not enforce tenancy, and a schema that can be wrong about
// whose data it returned is a schema worth not having.
//
// A row belonging to another profile comes back as ErrNotFound, never as a
// permission error: the caller must not be able to tell the two apart.
//
// Any write through this interface sets the row's source to 'user' and leaves
// it there. There is no method that sets a row back to 'seed'.
type Store interface {
	// ListRules returns the rule book, ordered by code. Retired rules are
	// included only when includeRetired is true.
	ListRules(ctx context.Context, profileID int64, includeRetired bool) ([]Rule, error)

	// GetRule returns one rule by code, retired or not.
	GetRule(ctx context.Context, profileID int64, code string) (Rule, error)

	// UpdateRule replaces the editable fields of one rule and marks the row as
	// the user's.
	UpdateRule(ctx context.Context, profileID int64, code string, in RuleUpdate) (Rule, error)

	// SetRuleActive retires or restores one rule and marks the row as the
	// user's. Retiring is how a rule is taken out of use: deleting it would
	// only invite the next reference seed to put it back, and a saved run
	// points at its code.
	SetRuleActive(ctx context.Context, profileID int64, code string, active bool) (Rule, error)

	// ListSettings returns the checker's settings, ordered by key.
	ListSettings(ctx context.Context, profileID int64) ([]Setting, error)

	// UpdateSetting replaces one setting's value and marks the row as the
	// user's.
	UpdateSetting(ctx context.Context, profileID int64, key string, valueInt int64) (Setting, error)

	// ListClientDefaults returns the defaults corpus, ordered by code.
	//
	// Nothing in the arithmetic calls this. It is here because a screen shows
	// the corpus and lets it be corrected, and for no other reason.
	ListClientDefaults(ctx context.Context, profileID int64) ([]ClientDefault, error)

	// UpdateClientDefault replaces one corpus row and marks it as the user's.
	UpdateClientDefault(ctx context.Context, profileID int64, code string, in ClientDefaultUpdate) (ClientDefault, error)

	// ListRuns returns saved runs, newest first, without their findings.
	ListRuns(ctx context.Context, profileID int64, limit int) ([]Run, error)

	// GetRun returns one saved run with its findings.
	GetRun(ctx context.Context, profileID int64, id int64) (Run, error)

	// CreateRun saves a run together with the report it produced. The report is
	// passed in rather than recomputed here: what a run said on the day is a
	// snapshot, and there must be exactly one place it is derived.
	CreateRun(ctx context.Context, profileID int64, in RunInput, report Report) (Run, error)
}

// DefaultProfileID is the profile a single-user install uses. Migration 0001
// creates it.
const DefaultProfileID int64 = 1
