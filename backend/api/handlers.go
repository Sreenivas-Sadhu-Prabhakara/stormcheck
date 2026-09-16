package api

import (
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- the rule book ---------------------------------------------------------

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	includeRetired := r.URL.Query().Get("includeRetired") == "true"

	rules, err := s.store.ListRules(r.Context(), pid, includeRetired)
	if err != nil {
		s.writeStoreError(w, r, "ListRules", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rulesToDTO(rules)})
}

func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	rule, err := s.store.GetRule(r.Context(), pid, r.PathValue("code"))
	if err != nil {
		s.writeStoreError(w, r, "GetRule", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleToDTO(rule))
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req ruleUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	update, errs := req.toDomain()
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	if errs := update.Validate(); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	rule, err := s.store.UpdateRule(r.Context(), pid, r.PathValue("code"), update)
	if err != nil {
		s.writeStoreError(w, r, "UpdateRule", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleToDTO(rule))
}

func (s *Server) handleSetRuleActive(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req ruleActiveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.Active == nil {
		writeError(w, http.StatusBadRequest, "active", "this field is required")
		return
	}

	rule, err := s.store.SetRuleActive(r.Context(), pid, r.PathValue("code"), *req.Active)
	if err != nil {
		s.writeStoreError(w, r, "SetRuleActive", err)
		return
	}
	writeJSON(w, http.StatusOK, ruleToDTO(rule))
}

// --- the checker's settings -------------------------------------------------

func (s *Server) handleListSettings(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		s.writeStoreError(w, r, "ListSettings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settingsToDTO(settings)})
}

func (s *Server) handleUpdateSetting(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req settingUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	if req.ValueInt == nil {
		writeError(w, http.StatusBadRequest, "valueInt", "this field is required")
		return
	}
	key := r.PathValue("key")
	if errs := (domain.SettingUpdate{ValueInt: *req.ValueInt}).Validate(key); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	setting, err := s.store.UpdateSetting(r.Context(), pid, key, *req.ValueInt)
	if err != nil {
		s.writeStoreError(w, r, "UpdateSetting", err)
		return
	}
	writeJSON(w, http.StatusOK, settingToDTO(setting))
}

// --- the defaults corpus ----------------------------------------------------

func (s *Server) handleListDefaults(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	defaults, err := s.store.ListClientDefaults(r.Context(), pid)
	if err != nil {
		s.writeStoreError(w, r, "ListClientDefaults", err)
		return
	}
	// The notice travels with the list as well as with each row, so a client
	// that renders the collection as a table has the words to put above it.
	writeJSON(w, http.StatusOK, map[string]any{
		"defaults": clientDefaultsToDTO(defaults),
		"notice":   domain.DefaultsNotice,
	})
}

func (s *Server) handleUpdateDefault(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req clientDefaultUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	update, errs := req.toDomain()
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	if errs := update.Validate(); !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	row, err := s.store.UpdateClientDefault(r.Context(), pid, r.PathValue("code"), update)
	if err != nil {
		s.writeStoreError(w, r, "UpdateClientDefault", err)
		return
	}
	writeJSON(w, http.StatusOK, clientDefaultToDTO(row))
}

// --- reading a chain file ---------------------------------------------------

// maxFilenameChars bounds the name a client may attach to a reading. It is a
// label on a report, not a path: nothing here opens a file.
const maxFilenameChars = 200

// handleAnalyse reads a chain file and returns the report without saving it.
//
// A reading is a question, not a record. The rule book and the settings come out
// of the database on every call, so a rule somebody retired governs the answer
// from the next question on.
func (s *Server) handleAnalyse(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req analyseRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}
	errs := domain.FieldErrors{}
	if req.Source == "" {
		errs.Add("source", "the chain file to read is required")
	}
	if len(req.Source) > domain.MaxChainBytes {
		errs.Add("source", "the chain file is larger than this app reads")
	}
	if n := utf8.RuneCountInString(req.Filename); n > maxFilenameChars {
		errs.Add("filename", "filename must be at most 200 characters")
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}
	filename := req.Filename
	if filename == "" {
		filename = "chain"
	}

	report, err := s.analyse(r, pid, req.Source, filename)
	if err != nil {
		s.writeStoreError(w, r, "Analyse", err)
		return
	}
	writeJSON(w, http.StatusOK, reportToDTO(report))
}

// analyse reads the corpus and the settings out of the store and runs the
// checker. It is the one place a report is produced, so the command line, the
// API and a saved run cannot disagree about what a file says.
func (s *Server) analyse(r *http.Request, pid int64, source, filename string) (domain.Report, error) {
	rules, err := s.store.ListRules(r.Context(), pid, false)
	if err != nil {
		return domain.Report{}, err
	}
	settings, err := s.store.ListSettings(r.Context(), pid)
	if err != nil {
		return domain.Report{}, err
	}
	return domain.Analyse(source, filename, domain.NewRuleSet(rules), domain.CheckSettingsFrom(settings)), nil
}

// --- saved runs -------------------------------------------------------------

func (s *Server) handleListRuns(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 {
			writeError(w, http.StatusBadRequest, "limit", "limit must be a positive whole number")
			return
		}
	}
	runs, err := s.store.ListRuns(r.Context(), pid, limit)
	if err != nil {
		s.writeStoreError(w, r, "ListRuns", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runsToDTO(runs)})
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "id", "id must be a positive whole number")
		return
	}
	run, err := s.store.GetRun(r.Context(), pid, id)
	if err != nil {
		s.writeStoreError(w, r, "GetRun", err)
		return
	}
	writeJSON(w, http.StatusOK, runToDTO(run))
}

// handleCreateRun reads a chain file and keeps the reading.
//
// The report is produced here and handed to the store, rather than the store
// reading the file a second time: what a run said on the day is a snapshot, and
// there must be exactly one place it is derived.
func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	pid, err := profileID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "X-Profile-Id", err.Error())
		return
	}

	var req createRunRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "body", err.Error())
		return
	}

	errs := domain.FieldErrors{}
	runDate, dateErr := domain.ParseDate(req.RunDate)
	if dateErr != nil {
		errs.Add("runDate", dateErr.Error())
	}
	in := domain.RunInput{
		Reference: req.Reference,
		Title:     req.Title,
		Filename:  req.Filename,
		RunDate:   runDate,
		Source:    req.Source,
	}
	for field, msg := range in.Validate() {
		// A date that did not parse is already reported; the emptiness check
		// would only repeat it in vaguer words.
		if field == "runDate" && dateErr != nil {
			continue
		}
		errs.Add(field, msg)
	}
	if !errs.OK() {
		writeFieldErrors(w, http.StatusBadRequest, errs)
		return
	}

	report, err := s.analyse(r, pid, in.Source, in.Filename)
	if err != nil {
		s.writeStoreError(w, r, "Analyse", err)
		return
	}
	if report.TooLarge {
		writeError(w, http.StatusBadRequest, "source", report.Note)
		return
	}
	if report.Truncated {
		writeError(w, http.StatusBadRequest, "source",
			"this reading stops at "+strconv.Itoa(report.TruncatedAt)+" findings, so it is not the whole list and is not kept")
		return
	}

	run, err := s.store.CreateRun(r.Context(), pid, in, report)
	if err != nil {
		s.writeStoreError(w, r, "CreateRun", err)
		return
	}
	writeJSON(w, http.StatusCreated, runToDTO(run))
}
