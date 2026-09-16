// Package api is the HTTP boundary: request and response shapes, validation of
// everything that arrives from a client, and the mapping from domain errors to
// status codes.
//
// It depends on domain.Store, never on the concrete SQLite type in
// backend/store.
package api

import "github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"

// unknown is what every figure that could not be computed is rendered as. A
// zero in its place would read as a fact.
const unknown = "—"

func millisDisplay(m domain.Millis, known bool) string {
	if !known {
		return unknown
	}
	return domain.FormatMillis(m)
}

// --- the rule book ---------------------------------------------------------

// ruleDTO is one rule on the wire.
//
// Source is on it deliberately. A screen that shows a reference-seeded row has
// to show whether it is still the shipped wording or the reader's own, and it
// can only do that if the API says which.
type ruleDTO struct {
	Code        string `json:"code"`
	Title       string `json:"title"`
	Tier        int64  `json:"tier"`
	TierLabel   string `json:"tierLabel"`
	TierInScale bool   `json:"tierInScale"`
	Rationale   string `json:"rationale"`
	LeavesOpen  string `json:"leavesOpen"`
	Active      bool   `json:"active"`
	Source      string `json:"source"`
	IsDefault   bool   `json:"isDefault"`
}

func ruleToDTO(r domain.Rule) ruleDTO {
	return ruleDTO{
		Code: r.Code, Title: r.Title, Tier: int64(r.Tier), TierLabel: r.Tier.Label(),
		TierInScale: r.Tier.InScale(),
		Rationale:   r.Rationale, LeavesOpen: r.LeavesOpen, Active: r.Active,
		Source: string(r.Source), IsDefault: r.Source.IsDefault(),
	}
}

func rulesToDTO(rules []domain.Rule) []ruleDTO {
	out := make([]ruleDTO, 0, len(rules))
	for _, r := range rules {
		out = append(out, ruleToDTO(r))
	}
	return out
}

// ruleUpdateRequest is the body of PUT /api/rules/{code}. Every field is
// required: the whole row is replaced, so there is no partial update whose
// omitted fields have to be guessed at. The code is not in it — it is the
// natural key saved runs point at.
type ruleUpdateRequest struct {
	Title      *string `json:"title"`
	Tier       *int64  `json:"tier"`
	Rationale  *string `json:"rationale"`
	LeavesOpen *string `json:"leavesOpen"`
}

// toDomain reports every missing field by name before any of them is read.
func (r ruleUpdateRequest) toDomain() (domain.RuleUpdate, domain.FieldErrors) {
	errs := domain.FieldErrors{}
	required := map[string]bool{
		"title":      r.Title != nil,
		"tier":       r.Tier != nil,
		"rationale":  r.Rationale != nil,
		"leavesOpen": r.LeavesOpen != nil,
	}
	for field, present := range required {
		if !present {
			errs.Add(field, "this field is required")
		}
	}
	if !errs.OK() {
		return domain.RuleUpdate{}, errs
	}
	return domain.RuleUpdate{
		Title: *r.Title, Tier: domain.Tier(*r.Tier),
		Rationale: *r.Rationale, LeavesOpen: *r.LeavesOpen,
	}, errs
}

// ruleActiveRequest is the body of PUT /api/rules/{code}/active. Retiring a rule
// is how it is taken out of use; there is no delete, because the next reference
// seed would put a deleted row back and a saved run points at its code.
type ruleActiveRequest struct {
	Active *bool `json:"active"`
}

// --- the checker's settings -------------------------------------------------

type settingDTO struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Unit      string `json:"unit"`
	ValueInt  int64  `json:"valueInt"`
	Source    string `json:"source"`
	IsDefault bool   `json:"isDefault"`
}

func settingToDTO(s domain.Setting) settingDTO {
	return settingDTO{
		Key: s.Key, Label: s.Label, Unit: s.Unit, ValueInt: s.ValueInt,
		Source: string(s.Source), IsDefault: s.Source.IsDefault(),
	}
}

func settingsToDTO(settings []domain.Setting) []settingDTO {
	out := make([]settingDTO, 0, len(settings))
	for _, s := range settings {
		out = append(out, settingToDTO(s))
	}
	return out
}

type settingUpdateRequest struct {
	ValueInt *int64 `json:"valueInt"`
}

// --- the defaults corpus ----------------------------------------------------

// clientDefaultDTO is one corpus row on the wire.
//
// Notice carries domain.DefaultsNotice on every row, so a client cannot render
// one of these without the words it must always be shown under.
type clientDefaultDTO struct {
	Code        string `json:"code"`
	Component   string `json:"component"`
	SettingName string `json:"settingName"`
	Value       string `json:"value"`
	DocQuote    string `json:"docQuote"`
	DocURL      string `json:"docUrl"`
	VerifiedOn  string `json:"verifiedOn"`
	Note        string `json:"note"`
	Notice      string `json:"notice"`
	Source      string `json:"source"`
	IsDefault   bool   `json:"isDefault"`
}

func clientDefaultToDTO(d domain.ClientDefault) clientDefaultDTO {
	return clientDefaultDTO{
		Code: d.Code, Component: d.Component, SettingName: d.SettingName, Value: d.Value,
		DocQuote: d.DocQuote, DocURL: d.DocURL, VerifiedOn: d.VerifiedOn, Note: d.Note,
		Notice: domain.DefaultsNotice,
		Source: string(d.Source), IsDefault: d.Source.IsDefault(),
	}
}

func clientDefaultsToDTO(defaults []domain.ClientDefault) []clientDefaultDTO {
	out := make([]clientDefaultDTO, 0, len(defaults))
	for _, d := range defaults {
		out = append(out, clientDefaultToDTO(d))
	}
	return out
}

type clientDefaultUpdateRequest struct {
	Component   *string `json:"component"`
	SettingName *string `json:"settingName"`
	Value       *string `json:"value"`
	DocQuote    *string `json:"docQuote"`
	DocURL      *string `json:"docUrl"`
	VerifiedOn  *string `json:"verifiedOn"`
	Note        *string `json:"note"`
}

func (r clientDefaultUpdateRequest) toDomain() (domain.ClientDefaultUpdate, domain.FieldErrors) {
	errs := domain.FieldErrors{}
	required := map[string]bool{
		"component":   r.Component != nil,
		"settingName": r.SettingName != nil,
		"value":       r.Value != nil,
		"docQuote":    r.DocQuote != nil,
		"docUrl":      r.DocURL != nil,
		"verifiedOn":  r.VerifiedOn != nil,
		"note":        r.Note != nil,
	}
	for field, present := range required {
		if !present {
			errs.Add(field, "this field is required")
		}
	}
	if !errs.OK() {
		return domain.ClientDefaultUpdate{}, errs
	}
	return domain.ClientDefaultUpdate{
		Component: *r.Component, SettingName: *r.SettingName, Value: *r.Value,
		DocQuote: *r.DocQuote, DocURL: *r.DocURL, VerifiedOn: *r.VerifiedOn, Note: *r.Note,
	}, errs
}

// --- reports ----------------------------------------------------------------

type findingDTO struct {
	FindingNo  int    `json:"findingNo"`
	RuleCode   string `json:"ruleCode"`
	Line       int    `json:"line"`
	Tier       int64  `json:"tier"`
	TierLabel  string `json:"tierLabel"`
	HopPath    string `json:"hopPath"`
	Excerpt    string `json:"excerpt"`
	Detail     string `json:"detail"`
	RuleTitle  string `json:"ruleTitle"`
	LeavesOpen string `json:"leavesOpen"`
}

func findingToDTO(f domain.Finding) findingDTO {
	return findingDTO{
		FindingNo: f.FindingNo, RuleCode: f.RuleCode, Line: f.Line,
		Tier: int64(f.Tier), TierLabel: f.Tier.Label(), HopPath: f.HopPath,
		Excerpt: f.Excerpt, Detail: f.Detail, RuleTitle: f.RuleTitle, LeavesOpen: f.LeavesOpen,
	}
}

func findingsToDTO(findings []domain.Finding) []findingDTO {
	out := make([]findingDTO, 0, len(findings))
	for _, f := range findings {
		out = append(out, findingToDTO(f))
	}
	return out
}

// termDTO is one line of a hop's working: the label, the arithmetic written out,
// and the result. The working is on the wire because a figure a reader cannot
// redo is a figure they have to take on trust.
type termDTO struct {
	Label   string `json:"label"`
	Working string `json:"working"`
	Value   string `json:"value"`
}

type nodeDTO struct {
	Name                 string    `json:"name"`
	Line                 int       `json:"line"`
	Depth                int       `json:"depth"`
	Path                 string    `json:"path"`
	TimeoutMillis        int64     `json:"timeoutMillis"`
	TimeoutDisplay       string    `json:"timeoutDisplay"`
	Attempts             int       `json:"attempts"`
	Jitter               string    `json:"jitter"`
	BudgetKind           string    `json:"budgetKind"`
	BudgetPercent        int64     `json:"budgetPercent"`
	HasBudget            bool      `json:"hasBudget"`
	AttemptsTotalDisplay string    `json:"attemptsTotalDisplay"`
	RetryDelayDisplay    string    `json:"retryDelayDisplay"`
	SpanMillis           int64     `json:"spanMillis"`
	SpanDisplay          string    `json:"spanDisplay"`
	SpanKnown            bool      `json:"spanKnown"`
	DemandMillis         int64     `json:"demandMillis"`
	DemandDisplay        string    `json:"demandDisplay"`
	DemandKnown          bool      `json:"demandKnown"`
	HeadroomMillis       int64     `json:"headroomMillis"`
	HeadroomDisplay      string    `json:"headroomDisplay"`
	HeadroomKnown        bool      `json:"headroomKnown"`
	Inverted             bool      `json:"inverted"`
	CeilingBP            int64     `json:"ceilingBp"`
	CeilingDisplay       string    `json:"ceilingDisplay"`
	BudgetedBP           int64     `json:"budgetedBp"`
	BudgetedDisplay      string    `json:"budgetedDisplay"`
	Usable               bool      `json:"usable"`
	Terms                []termDTO `json:"terms"`
}

func nodeToDTO(n domain.NodeResult) nodeDTO {
	h := n.Hop
	out := nodeDTO{
		Name: h.Name, Line: h.Line, Depth: h.Depth, Path: h.Path(),
		TimeoutMillis: int64(h.TimeoutMillis), TimeoutDisplay: millisDisplay(h.TimeoutMillis, h.Usable),
		Attempts: h.Attempts, Jitter: string(h.Jitter),
		AttemptsTotalDisplay: millisDisplay(n.AttemptsTotalMillis, n.SpanKnown),
		RetryDelayDisplay:    domain.FormatMillis(n.RetryDelayMillis),
		SpanMillis:           int64(n.SpanMillis), SpanDisplay: millisDisplay(n.SpanMillis, n.SpanKnown),
		SpanKnown:    n.SpanKnown,
		DemandMillis: int64(n.DemandMillis), DemandDisplay: millisDisplay(n.DemandMillis, n.DemandKnown),
		DemandKnown:    n.DemandKnown,
		HeadroomMillis: int64(n.HeadroomMillis), HeadroomDisplay: millisDisplay(n.HeadroomMillis, n.HeadroomKnown),
		HeadroomKnown: n.HeadroomKnown,
		Inverted:      n.HeadroomKnown && n.HeadroomMillis < 0,
		CeilingBP:     n.CeilingBP, CeilingDisplay: domain.FormatTimes(n.CeilingBP),
		BudgetedBP: n.BudgetedBP, BudgetedDisplay: domain.FormatTimes(n.BudgetedBP),
		Usable: h.Usable,
		Terms:  make([]termDTO, 0, len(n.Terms)),
	}
	if h.Budget != nil {
		out.HasBudget = true
		out.BudgetKind = h.Budget.Kind
		out.BudgetPercent = h.Budget.Percent
	}
	for _, t := range n.Terms {
		out.Terms = append(out.Terms, termDTO{Label: t.Label, Working: t.Working, Value: t.Value})
	}
	return out
}

// reportDTO is one reading of one chain file.
//
// The four label fields carry domain's own wording for what each figure is.
// They are on the wire rather than written into each client so that the command
// line, the interface and both pages cannot describe the same number
// differently.
type reportDTO struct {
	Filename  string `json:"filename"`
	LineCount int    `json:"lineCount"`
	HopCount  int    `json:"hopCount"`

	Nodes    []nodeDTO    `json:"nodes"`
	Findings []findingDTO `json:"findings"`

	WorstSpanMillis  int64  `json:"worstSpanMillis"`
	WorstSpanDisplay string `json:"worstSpanDisplay"`
	WorstSpanKnown   bool   `json:"worstSpanKnown"`
	SpanLabel        string `json:"spanLabel"`

	LeafCeilingBP      int64  `json:"leafCeilingBp"`
	LeafCeilingDisplay string `json:"leafCeilingDisplay"`
	LeafCeilingPath    string `json:"leafCeilingPath"`
	CeilingLabel       string `json:"ceilingLabel"`
	CeilingClamped     bool   `json:"ceilingClamped"`

	BudgetedBP      int64  `json:"budgetedBp"`
	BudgetedDisplay string `json:"budgetedDisplay"`
	BudgetedPath    string `json:"budgetedPath"`
	BudgetedLabel   string `json:"budgetedLabel"`
	BudgetedClamped bool   `json:"budgetedClamped"`
	BudgetDeclared  bool   `json:"budgetDeclared"`
	NoBudgetNote    string `json:"noBudgetNote"`

	Empty       bool   `json:"empty"`
	SingleHop   bool   `json:"singleHop"`
	Note        string `json:"note"`
	Truncated   bool   `json:"truncated"`
	TruncatedAt int    `json:"truncatedAt"`
	TooLarge    bool   `json:"tooLarge"`
	SizeBytes   int    `json:"sizeBytes"`
	LimitBytes  int    `json:"limitBytes"`

	RulesInForce int    `json:"rulesInForce"`
	Text         string `json:"text"`
}

func reportToDTO(r domain.Report) reportDTO {
	nodes := make([]nodeDTO, 0, len(r.Nodes))
	for _, n := range r.Nodes {
		nodes = append(nodes, nodeToDTO(n))
	}
	out := reportDTO{
		Filename: r.Filename, LineCount: r.LineCount, HopCount: r.HopCount,
		Nodes: nodes, Findings: findingsToDTO(r.Findings),

		WorstSpanMillis:  int64(r.WorstSpanMillis),
		WorstSpanDisplay: millisDisplay(r.WorstSpanMillis, r.WorstSpanKnown),
		WorstSpanKnown:   r.WorstSpanKnown,
		SpanLabel:        domain.SpanLabel,

		LeafCeilingBP:      r.LeafCeilingBP,
		LeafCeilingDisplay: domain.FormatTimes(r.LeafCeilingBP),
		LeafCeilingPath:    r.LeafCeilingPath,
		CeilingLabel:       domain.CeilingLabel,
		CeilingClamped:     r.CeilingClamped,

		BudgetedBP:      r.BudgetedCeilingBP,
		BudgetedPath:    r.BudgetedCeilingPath,
		BudgetedLabel:   domain.BudgetedLabel,
		BudgetedClamped: r.BudgetedClamped,
		BudgetDeclared:  r.BudgetDeclared,
		NoBudgetNote:    domain.NoBudgetNote,

		Empty: r.Empty, SingleHop: r.SingleHop, Note: r.Note,
		Truncated: r.Truncated, TruncatedAt: r.TruncatedAt,
		TooLarge: r.TooLarge, SizeBytes: r.SizeBytes, LimitBytes: r.LimitBytes,
		RulesInForce: r.RulesInForce,
		Text:         r.Text(domain.TextOptions{Verbose: true}),
	}
	// With no budget declared anywhere there is no second figure at all, and an
	// em-dash is what says so. Rendering 0.00× here would be a figure nobody
	// computed.
	if r.BudgetDeclared {
		out.BudgetedDisplay = domain.FormatTimes(r.BudgetedCeilingBP)
	} else {
		out.BudgetedDisplay = unknown
	}
	return out
}

// --- saved runs -------------------------------------------------------------

// analyseRequest is the body of POST /api/analyse: read a chain file without
// saving it.
type analyseRequest struct {
	Filename string `json:"filename"`
	Source   string `json:"source"`
}

// createRunRequest is the body of POST /api/runs.
type createRunRequest struct {
	Reference string `json:"reference"`
	Title     string `json:"title"`
	Filename  string `json:"filename"`
	RunDate   string `json:"runDate"`
	Source    string `json:"source"`
}

// runDTO is a saved run. Its figures are the snapshot taken when the file was
// read, not a fresh reading, so editing a rule cannot move a number in a run
// that has already been kept.
//
// SourceText is on the wire because a report without the bytes it was made from
// cannot be re-derived, and the interface offers exactly that: read this file
// again under today's rule book and see what changed.
type runDTO struct {
	ID                 int64        `json:"id"`
	Reference          string       `json:"reference"`
	Title              string       `json:"title"`
	Filename           string       `json:"filename"`
	RunDate            string       `json:"runDate"`
	SourceText         string       `json:"sourceText"`
	LineCount          int          `json:"lineCount"`
	HopCount           int          `json:"hopCount"`
	FindingCount       int          `json:"findingCount"`
	WorstSpanMillis    int64        `json:"worstSpanMillis"`
	WorstSpanDisplay   string       `json:"worstSpanDisplay"`
	WorstSpanKnown     bool         `json:"worstSpanKnown"`
	SpanLabel          string       `json:"spanLabel"`
	LeafCeilingBP      int64        `json:"leafCeilingBp"`
	LeafCeilingDisplay string       `json:"leafCeilingDisplay"`
	LeafCeilingPath    string       `json:"leafCeilingPath"`
	CeilingLabel       string       `json:"ceilingLabel"`
	BudgetedBP         int64        `json:"budgetedBp"`
	BudgetedDisplay    string       `json:"budgetedDisplay"`
	BudgetedLabel      string       `json:"budgetedLabel"`
	BudgetDeclared     bool         `json:"budgetDeclared"`
	NoBudgetNote       string       `json:"noBudgetNote"`
	IsSample           bool         `json:"isSample"`
	SampleMarker       string       `json:"sampleMarker"`
	Source             string       `json:"source"`
	Findings           []findingDTO `json:"findings"`
}

func runToDTO(r domain.Run) runDTO {
	out := runDTO{
		ID: r.ID, Reference: r.Reference, Title: r.Title, Filename: r.Filename,
		RunDate: r.RunDate.String(), SourceText: r.Source,
		LineCount: r.LineCount, HopCount: r.HopCount, FindingCount: r.FindingCount,
		WorstSpanMillis:  int64(r.WorstSpanMillis),
		WorstSpanDisplay: millisDisplay(r.WorstSpanMillis, r.WorstSpanKnown),
		WorstSpanKnown:   r.WorstSpanKnown,
		SpanLabel:        domain.SpanLabel,
		LeafCeilingBP:    r.LeafCeilingBP, LeafCeilingDisplay: domain.FormatTimes(r.LeafCeilingBP),
		LeafCeilingPath: r.LeafCeilingPath, CeilingLabel: domain.CeilingLabel,
		BudgetedBP: r.BudgetedBP, BudgetedLabel: domain.BudgetedLabel,
		BudgetDeclared: r.BudgetDeclared, NoBudgetNote: domain.NoBudgetNote,
		IsSample: r.IsSample(), SampleMarker: domain.SampleReferencePrefix,
		Source:   string(r.Provenance),
		Findings: findingsToDTO(r.Findings),
	}
	if r.BudgetDeclared {
		out.BudgetedDisplay = domain.FormatTimes(r.BudgetedBP)
	} else {
		out.BudgetedDisplay = unknown
	}
	return out
}

func runsToDTO(runs []domain.Run) []runDTO {
	out := make([]runDTO, 0, len(runs))
	for _, r := range runs {
		out = append(out, runToDTO(r))
	}
	return out
}
