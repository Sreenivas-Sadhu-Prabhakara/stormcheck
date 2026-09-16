package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/store"
)

// seedRuleSetAndSettings builds the rule book and the settings the same way the
// server does: by migrating a throwaway database and applying the reference
// seed to it, then reading the rows back.
//
// It deliberately does not carry its own copy of the corpus. A generator that
// held its own list would drift from db/seed/reference.sql, and the sample rows
// it writes would then be produced under a rule book nobody ships.
func seedRuleSetAndSettings() (domain.RuleSet, domain.CheckSettings) {
	dir, err := os.MkdirTemp("", "gendemo")
	if err != nil {
		fail(err)
	}
	defer os.RemoveAll(dir)

	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(dir, "gendemo.db"))
	if err != nil {
		fail(err)
	}
	defer db.Close()

	if _, err := store.Migrate(ctx, db.DB()); err != nil {
		fail(err)
	}
	if err := store.Seed(ctx, db.DB(), store.SeedNone); err != nil {
		fail(err)
	}

	rules, err := db.ListRules(ctx, domain.DefaultProfileID, false)
	if err != nil {
		fail(err)
	}
	settings, err := db.ListSettings(ctx, domain.DefaultProfileID)
	if err != nil {
		fail(err)
	}
	return domain.NewRuleSet(rules), domain.CheckSettingsFrom(settings)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "gendemo:", err)
	os.Exit(1)
}
