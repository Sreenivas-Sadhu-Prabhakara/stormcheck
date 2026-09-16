package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// DefaultsNotice is the one label every shipped default in the corpus is shown
// under, in the interface, on the command line and on both pages. It is written
// once here so the three cannot drift apart.
//
// It says "commonly seen" and not "the default", because a default is a
// property of a version, a distribution and a file somebody may already have
// changed, and this program cannot see any of those.
const DefaultsNotice = "commonly seen default — confirm in your own config"

// ClientDefault is one row of the defaults corpus: a retry or timeout setting
// as a named piece of software's documentation states it, with the sentence
// that states it, the page it is on, and the day somebody opened that page.
//
// TWO THINGS ABOUT THIS TABLE, BOTH DELIBERATE.
//
// First, the arithmetic never reads it. Nothing in Analyse takes a
// ClientDefault, and nothing in this package looks one up while computing a
// span, a headroom or a ceiling. Every figure in a report comes from the chain
// file the reader typed. That separation is what stops a row that has gone stale
// — a version bumped, a distribution patched, a page rewritten — from corrupting
// a computation that was correct. The worst a stale row here can do is show a
// reader a value to check against their own config, which is the whole of what
// it is for.
//
// Second, every row is prefilled and editable. It is a starting point for
// somebody filling in a chain file, not an authority: DefaultsNotice is shown
// against every one of them, the URL is there so it can be opened, and
// VerifiedOn says when it was last looked at rather than implying it is true
// today.
type ClientDefault struct {
	ID          int64
	Code        string
	Component   string
	SettingName string
	Value       string
	DocQuote    string
	DocURL      string
	VerifiedOn  string
	Note        string
	Source      Source
	UpdatedAt   time.Time
}

// ClientDefaultUpdate is an edit to one corpus row. Everything except the code
// can be changed, because the whole row is somebody's to correct: a shop that
// has pinned an older version has a different value and a different page, and a
// corpus that could not be corrected would be a corpus that lies to them.
type ClientDefaultUpdate struct {
	Component   string
	SettingName string
	Value       string
	DocQuote    string
	DocURL      string
	VerifiedOn  string
	Note        string
}

// Validate bounds a corpus edit.
//
// The date is checked HERE rather than by a column constraint, for the reason
// A1 in the contract gives: a shape check in SQL is not a semantic rule, and a
// value only the column rejects arrives as a driver error instead of as a
// message naming the field. ParseDate does the real work — it rejects 2026-13-01
// and 2026-02-30, which no pattern check can.
func (u ClientDefaultUpdate) Validate() FieldErrors {
	errs := FieldErrors{}
	if n := utf8.RuneCountInString(u.Component); n < 1 || n > 80 {
		errs.Add("component", "the software's name must be between 1 and 80 characters")
	}
	if n := utf8.RuneCountInString(u.SettingName); n < 1 || n > 120 {
		errs.Add("settingName", "the setting's name must be between 1 and 120 characters")
	}
	if n := utf8.RuneCountInString(u.Value); n < 1 || n > 200 {
		errs.Add("value", "the value must be between 1 and 200 characters")
	}
	if n := utf8.RuneCountInString(u.DocQuote); n < 1 || n > 1000 {
		errs.Add("docQuote", "quote the sentence the value comes from, between 1 and 1000 characters; "+
			"a row with no quote is a row nobody can check")
	}
	if n := utf8.RuneCountInString(u.DocURL); n < 1 || n > 300 {
		errs.Add("docUrl", "the page the quote is on must be between 1 and 300 characters")
	} else if !strings.HasPrefix(u.DocURL, "https://") && !strings.HasPrefix(u.DocURL, "http://") {
		errs.Add("docUrl", "the page must be a http:// or https:// address, so it can be opened and checked")
	}
	if _, err := ParseDate(u.VerifiedOn); err != nil {
		errs.Add("verifiedOn", "the day the page was last opened, as YYYY-MM-DD: "+err.Error())
	}
	if utf8.RuneCountInString(u.Note) > 400 {
		errs.Add("note", "the note must be at most 400 characters")
	}
	return errs
}
