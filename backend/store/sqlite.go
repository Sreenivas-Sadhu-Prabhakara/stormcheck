package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	sqlitedriver "modernc.org/sqlite"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
)

// SQLite implements domain.Store on top of database/sql and modernc.org/sqlite.
//
// modernc.org/sqlite is a pure-Go translation of SQLite, so nothing here needs
// cgo and the shipped product is one static binary and one file. The database is
// that file: there is no server to install, no port to open and no password to
// keep.
//
// Four rules hold across every statement in this file:
//
//   - Every value is bound as a ? placeholder. No SQL is built by concatenating
//     or formatting a value in, and no identifier comes from input. (SQLite's
//     positional placeholder is ?, not $1; that is the only thing this file
//     borrows from the driver's dialect.)
//   - Every statement filters on profile_id, and every write to a
//     provenance-bearing table sets source = 'user' explicitly in the same
//     statement. The flip is permanent: nothing here ever writes 'seed'. That is
//     what makes the reference seed safe to re-apply on every start.
//   - A date crosses this boundary as the strict YYYY-MM-DD text the domain
//     already parses and prints. SQLite has no date type, so the column is TEXT
//     with a GLOB shape check, and the semantic rule (a month is 01 to 12) is
//     domain.ParseDate's, where it can be answered with a 400 rather than a 500.
//   - A timestamp is TEXT in ISO-8601 UTC to the second, written by the Go side
//     or by the column default, and read back through time.Parse.
type SQLite struct {
	db *sql.DB
}

// timestampLayout is the one accepted form for a stored timestamp: ISO-8601,
// UTC, to the second. db/migrations spells the same shape as a GLOB check, and
// its column defaults produce it with strftime.
const timestampLayout = "2006-01-02T15:04:05Z"

// nowTimestamp is what every write stores in an updated_at column.
func nowTimestamp() string { return time.Now().UTC().Format(timestampLayout) }

// parseTimestamp reads a stored timestamp back. A column that does not hold the
// shape is an error rather than a zero time: a silently zeroed timestamp is a
// wrong figure presented as a fact.
func parseTimestamp(s string) (time.Time, error) {
	t, err := time.Parse(timestampLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("timestamp %q is not %s: %w", s, timestampLayout, err)
	}
	return t, nil
}

// DSN builds the connection string for a database file.
//
// The three pragmas are not optional, and each one is a defect this stack has
// already paid for somewhere:
//
//   - busy_timeout: a lock that is held is waited for rather than reported as a
//     failure straight away. It is set FIRST, before the other two, because the
//     pragmas are applied in the order they appear and setting journal_mode
//     itself takes a lock: with busy_timeout last, two processes opening the
//     same fresh file race on the WAL conversion and one of them fails its very
//     first ping with SQLITE_BUSY.
//   - foreign_keys(1): SQLite enforces no foreign key at all unless the
//     connection asks it to, and the default is OFF. Without this the composite
//     tenancy keys in db/migrations are decoration.
//   - journal_mode(WAL): a reader does not block the writer, so the interface
//     can read while a save is in flight. WAL is a property of the file, so it
//     survives the connection that set it.
//
// _txlock=immediate makes every explicit transaction begin as BEGIN IMMEDIATE,
// which takes the database's write lock at BEGIN rather than at the first write.
// That is what lets backend/store/migrate.go read the ledger and apply a
// migration as one atomic unit: a second process starting against the same fresh
// file waits for the first to commit and then reads a ledger that already names
// the migration, instead of deciding to apply it too and dying on the ledger's
// UNIQUE constraint. Every transaction this package opens is a write
// transaction, so nothing pays for the stricter lock.
func DSN(path string) string {
	return "file:" + path +
		"?_txlock=immediate" +
		"&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
}

// Open creates the database file's directory if it is missing, connects,
// verifies the connection and returns the store. It does not migrate or seed;
// the caller does that, in that order, so the sequence is visible at the call
// site.
func Open(ctx context.Context, path string) (*SQLite, error) {
	if path == "" {
		return nil, errors.New("no database path")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
	}
	db, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One connection, deliberately.
	//
	// This is a single-user local app with one writer, and SQLite takes a
	// database-wide write lock. A pool of connections here does not buy
	// concurrency, it buys SQLITE_BUSY: two pooled connections that both want to
	// write race for the same lock and one of them loses. Serialising at the
	// pool is the cheap, correct answer, and it also means the per-connection
	// pragmas above are set once and stay set.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if err := pingWithRetry(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping %s: %w", path, err)
	}
	return &SQLite{db: db}, nil
}

// openBusyRetryFor is how long Open waits out a database another process is
// still setting up. It matches the busy_timeout in DSN, so the two ways of
// waiting for a lock give up after the same interval.
const openBusyRetryFor = 5 * time.Second

// pingWithRetry pings, and retries while the answer is SQLITE_BUSY.
//
// The retry is not belt-and-braces over the busy_timeout in DSN; it covers a
// case that pragma provably cannot. The first connection to a brand-new file
// runs PRAGMA journal_mode(WAL), which converts the file and needs the
// database's exclusive lock, and SQLite answers that one SQLITE_BUSY straight
// away instead of invoking the busy handler. So two processes started together
// against a path that does not exist yet — which is exactly what
// `ls *.chain | xargs -P4 -n1 stormcheck` does — could have one of them fail its
// very first ping in a couple of milliseconds, on a database that was about to
// be perfectly usable.
//
// A ping that fails for any other reason is returned at once: a missing
// directory or a corrupt file is not something waiting fixes.
func pingWithRetry(ctx context.Context, db *sql.DB) error {
	deadline := time.Now().Add(openBusyRetryFor)
	delay := 2 * time.Millisecond
	for {
		err := db.PingContext(ctx)
		if err == nil || !isBusy(err) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		if delay < 100*time.Millisecond {
			delay *= 2
		}
	}
}

// isBusy reports whether err is SQLITE_BUSY in any of its extended forms. The
// extended codes are the primary code in the low byte plus a reason in the high
// bits, so the low byte is what identifies the family.
func isBusy(err error) bool {
	var sqlErr *sqlitedriver.Error
	if !errors.As(err, &sqlErr) {
		return false
	}
	return sqlErr.Code()&0xff == sqliteBusy
}

// sqliteBusy is SQLITE_BUSY, the primary result code for "the database file is
// locked by another connection".
const sqliteBusy = 5

// New wraps an existing handle. Tests use it; the server uses Open.
func New(db *sql.DB) *SQLite { return &SQLite{db: db} }

// DB exposes the handle for the migration and seed runners.
func (s *SQLite) DB() *sql.DB { return s.db }

// Close releases the handle.
func (s *SQLite) Close() error { return s.db.Close() }

// Version returns the SQLite library version the binary was built against.
//
// It is not decoration: the reference seed's merge rule is written as
// ON CONFLICT ... DO UPDATE ... WHERE, which arrived in SQLite 3.24.0, and the
// RETURNING clauses in this file arrived in 3.35.0. On a library older than that
// the seed would not parse, so the server prints what it actually got.
func (s *SQLite) Version(ctx context.Context) (string, error) {
	var v string
	if err := s.db.QueryRowContext(ctx, `SELECT sqlite_version()`).Scan(&v); err != nil {
		return "", fmt.Errorf("read sqlite_version: %w", err)
	}
	return v, nil
}

// Compile-time proof that the SQLite implementation satisfies the interface the
// domain declared. This is the only place the two meet.
var _ domain.Store = (*SQLite)(nil)

// maxListLimit caps any list query, so a client cannot ask for the whole table.
const maxListLimit = 500

// --- the rule book ---------------------------------------------------------

const ruleColumns = `id, code, title, tier, rationale, leaves_open, active, source, updated_at`

// ListRules returns the rule book ordered by code.
func (s *SQLite) ListRules(ctx context.Context, profileID int64, includeRetired bool) ([]domain.Rule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+ruleColumns+`
		  FROM check_rule
		 WHERE profile_id = ?
		   AND (active = 1 OR ? = 1)
		 ORDER BY code`, profileID, includeRetired)
	if err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	defer rows.Close()

	out := []domain.Rule{}
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, fmt.Errorf("list rules: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list rules: %w", err)
	}
	return out, nil
}

// GetRule returns one rule by code, retired or not.
func (s *SQLite) GetRule(ctx context.Context, profileID int64, code string) (domain.Rule, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+ruleColumns+`
		  FROM check_rule
		 WHERE profile_id = ? AND code = ?`, profileID, code)
	r, err := scanRule(row)
	if err != nil {
		return domain.Rule{}, wrapNotFound("get rule", err)
	}
	return r, nil
}

// UpdateRule replaces the editable fields of one rule. It sets source = 'user',
// which takes the row out of the reference seed's reach for good.
func (s *SQLite) UpdateRule(ctx context.Context, profileID int64, code string, in domain.RuleUpdate) (domain.Rule, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE check_rule
		   SET title       = ?,
		       tier        = ?,
		       rationale   = ?,
		       leaves_open = ?,
		       source      = 'user',
		       updated_at  = ?
		 WHERE profile_id = ? AND code = ?
		RETURNING `+ruleColumns,
		in.Title, int64(in.Tier), in.Rationale, in.LeavesOpen,
		nowTimestamp(), profileID, code)
	r, err := scanRule(row)
	if err != nil {
		return domain.Rule{}, wrapNotFound("update rule", err)
	}
	return r, nil
}

// SetRuleActive retires or restores one rule. It also sets source = 'user': a
// retirement is somebody's decision, and the next reference seed must not undo
// it.
func (s *SQLite) SetRuleActive(ctx context.Context, profileID int64, code string, active bool) (domain.Rule, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE check_rule
		   SET active     = ?,
		       source     = 'user',
		       updated_at = ?
		 WHERE profile_id = ? AND code = ?
		RETURNING `+ruleColumns, active, nowTimestamp(), profileID, code)
	r, err := scanRule(row)
	if err != nil {
		return domain.Rule{}, wrapNotFound("set rule active", err)
	}
	return r, nil
}

// --- the checker's settings -------------------------------------------------

const settingColumns = `id, setting_key, label, unit, value_int, source, updated_at`

// ListSettings returns the checker's settings ordered by key.
func (s *SQLite) ListSettings(ctx context.Context, profileID int64) ([]domain.Setting, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+settingColumns+`
		  FROM analysis_setting
		 WHERE profile_id = ?
		 ORDER BY setting_key`, profileID)
	if err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	defer rows.Close()

	out := []domain.Setting{}
	for rows.Next() {
		st, err := scanSetting(rows)
		if err != nil {
			return nil, fmt.Errorf("list settings: %w", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list settings: %w", err)
	}
	return out, nil
}

// UpdateSetting replaces one setting's value and marks it as the user's.
func (s *SQLite) UpdateSetting(ctx context.Context, profileID int64, key string, valueInt int64) (domain.Setting, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE analysis_setting
		   SET value_int  = ?,
		       source     = 'user',
		       updated_at = ?
		 WHERE profile_id = ? AND setting_key = ?
		RETURNING `+settingColumns, valueInt, nowTimestamp(), profileID, key)
	st, err := scanSetting(row)
	if err != nil {
		return domain.Setting{}, wrapNotFound("update setting", err)
	}
	return st, nil
}

// --- the defaults corpus ----------------------------------------------------

const clientDefaultColumns = `id, code, component, setting_name, value_text, doc_quote,
	                          doc_url, verified_on, note, source, updated_at`

// ListClientDefaults returns the defaults corpus ordered by code.
//
// Nothing that computes a figure calls this. It is here for the screen that
// shows the corpus and lets it be corrected, and the separation is the point:
// a row that has gone stale cannot move a number in a report, because no number
// in a report was ever computed from one.
func (s *SQLite) ListClientDefaults(ctx context.Context, profileID int64) ([]domain.ClientDefault, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+clientDefaultColumns+`
		  FROM client_default
		 WHERE profile_id = ?
		 ORDER BY code`, profileID)
	if err != nil {
		return nil, fmt.Errorf("list defaults: %w", err)
	}
	defer rows.Close()

	out := []domain.ClientDefault{}
	for rows.Next() {
		d, err := scanClientDefault(rows)
		if err != nil {
			return nil, fmt.Errorf("list defaults: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list defaults: %w", err)
	}
	return out, nil
}

// UpdateClientDefault replaces one corpus row and marks it as the user's.
func (s *SQLite) UpdateClientDefault(ctx context.Context, profileID int64, code string, in domain.ClientDefaultUpdate) (domain.ClientDefault, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE client_default
		   SET component    = ?,
		       setting_name = ?,
		       value_text   = ?,
		       doc_quote    = ?,
		       doc_url      = ?,
		       verified_on  = ?,
		       note         = ?,
		       source       = 'user',
		       updated_at   = ?
		 WHERE profile_id = ? AND code = ?
		RETURNING `+clientDefaultColumns,
		in.Component, in.SettingName, in.Value, in.DocQuote, in.DocURL, in.VerifiedOn, in.Note,
		nowTimestamp(), profileID, code)
	d, err := scanClientDefault(row)
	if err != nil {
		return domain.ClientDefault{}, wrapNotFound("update default", err)
	}
	return d, nil
}

// --- saved runs -------------------------------------------------------------

const runColumns = `id, reference, title, filename, run_date, source_text,
	                line_count, hop_count, finding_count, worst_span_millis, worst_span_known,
	                leaf_ceiling_bp, leaf_ceiling_path, budgeted_bp, budget_declared, source`

// ListRuns returns saved runs, newest first, without their findings.
func (s *SQLite) ListRuns(ctx context.Context, profileID int64, limit int) ([]domain.Run, error) {
	if limit <= 0 || limit > maxListLimit {
		limit = maxListLimit
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+runColumns+`
		  FROM chain_run
		 WHERE profile_id = ?
		 ORDER BY run_date DESC, id DESC
		 LIMIT ?`, profileID, limit)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()

	out := []domain.Run{}
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, fmt.Errorf("list runs: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	return out, nil
}

// GetRun returns one saved run with its findings.
func (s *SQLite) GetRun(ctx context.Context, profileID int64, id int64) (domain.Run, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT `+runColumns+`
		  FROM chain_run
		 WHERE profile_id = ? AND id = ?`, profileID, id)
	run, err := scanRun(row)
	if err != nil {
		return domain.Run{}, wrapNotFound("get run", err)
	}

	findings, err := s.runFindings(ctx, profileID, id)
	if err != nil {
		return domain.Run{}, err
	}
	run.Findings = findings
	return run, nil
}

func (s *SQLite) runFindings(ctx context.Context, profileID, runID int64) ([]domain.Finding, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT finding_no, rule_code, line_no, tier, hop_path, excerpt, detail,
		       rule_title, leaves_open
		  FROM chain_finding
		 WHERE profile_id = ? AND run_id = ?
		 ORDER BY finding_no`, profileID, runID)
	if err != nil {
		return nil, fmt.Errorf("get findings: %w", err)
	}
	defer rows.Close()

	out := []domain.Finding{}
	for rows.Next() {
		var (
			f    domain.Finding
			tier int64
		)
		if err := rows.Scan(&f.FindingNo, &f.RuleCode, &f.Line, &tier, &f.HopPath,
			&f.Excerpt, &f.Detail, &f.RuleTitle, &f.LeavesOpen); err != nil {
			return nil, fmt.Errorf("get findings: %w", err)
		}
		f.Tier = domain.Tier(tier)
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get findings: %w", err)
	}
	return out, nil
}

// CreateRun saves a run and its findings, in one transaction.
//
// The findings come from the report the caller produced, not from a second run
// in here: what a report said on the day is a snapshot, and there must be
// exactly one place it is derived.
func (s *SQLite) CreateRun(ctx context.Context, profileID int64, in domain.RunInput, report domain.Report) (domain.Run, error) {
	if report.TooLarge {
		return domain.Run{}, errors.New("refusing to save a report of a file that was never read")
	}
	if report.Truncated {
		return domain.Run{}, fmt.Errorf("refusing to save a report that stops at %d findings: it is not the whole list", report.TruncatedAt)
	}

	var saved domain.Run
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `
			INSERT INTO chain_run (profile_id, reference, title, filename, run_date, source_text,
			                       line_count, hop_count, finding_count, worst_span_millis, worst_span_known,
			                       leaf_ceiling_bp, leaf_ceiling_path, budgeted_bp, budget_declared, source)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'user')
			RETURNING `+runColumns,
			profileID, in.Reference, in.Title, in.Filename, in.RunDate.String(), in.Source,
			report.LineCount, report.HopCount, len(report.Findings),
			int64(report.WorstSpanMillis), report.WorstSpanKnown,
			report.LeafCeilingBP, report.LeafCeilingPath,
			report.BudgetedCeilingBP, report.BudgetDeclared)
		run, err := scanRun(row)
		if err != nil {
			return err
		}

		for _, f := range report.Findings {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
				                           hop_path, excerpt, detail, rule_title, leaves_open)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				profileID, run.ID, f.FindingNo, f.RuleCode, f.Line, int64(f.Tier),
				f.HopPath, f.Excerpt, f.Detail, f.RuleTitle, f.LeavesOpen); err != nil {
				return err
			}
			run.Findings = append(run.Findings, f)
		}

		saved = run
		return nil
	})
	if err != nil {
		if isUniqueViolation(err) {
			return domain.Run{}, fmt.Errorf("save run %q: %w", in.Reference, domain.ErrDuplicate)
		}
		return domain.Run{}, fmt.Errorf("save run: %w", err)
	}
	return saved, nil
}

// withTx runs fn inside one transaction and rolls back on any error or panic.
//
// database/sql has no BeginFunc, so this is it: a few lines, in one place, so no
// call site has to remember the rollback.
func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				err = fmt.Errorf("rollback after panic: %w", rbErr)
			}
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			return fmt.Errorf("%w (rollback also failed: %v)", err, rbErr)
		}
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// rowScanner is satisfied by both *sql.Row and *sql.Rows, so one scan helper
// serves the single-row and the many-row queries.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanRule(row rowScanner) (domain.Rule, error) {
	var (
		r         domain.Rule
		tier      int64
		source    string
		updatedAt string
	)
	err := row.Scan(&r.ID, &r.Code, &r.Title, &tier, &r.Rationale, &r.LeavesOpen,
		&r.Active, &source, &updatedAt)
	if err != nil {
		return domain.Rule{}, err
	}
	// A tier outside the four-step scale is carried through as it stands rather
	// than clamped. The interface renders it as "outside the four-step scale",
	// which is true; clamping it to 4 would present somebody's typo as a
	// severity this app assigned.
	r.Tier = domain.Tier(tier)
	r.Source = domain.Source(source)
	if r.UpdatedAt, err = parseTimestamp(updatedAt); err != nil {
		return domain.Rule{}, err
	}
	return r, nil
}

func scanSetting(row rowScanner) (domain.Setting, error) {
	var (
		st        domain.Setting
		source    string
		updatedAt string
	)
	err := row.Scan(&st.ID, &st.Key, &st.Label, &st.Unit, &st.ValueInt, &source, &updatedAt)
	if err != nil {
		return domain.Setting{}, err
	}
	st.Source = domain.Source(source)
	if st.UpdatedAt, err = parseTimestamp(updatedAt); err != nil {
		return domain.Setting{}, err
	}
	return st, nil
}

func scanClientDefault(row rowScanner) (domain.ClientDefault, error) {
	var (
		d         domain.ClientDefault
		source    string
		updatedAt string
	)
	err := row.Scan(&d.ID, &d.Code, &d.Component, &d.SettingName, &d.Value, &d.DocQuote,
		&d.DocURL, &d.VerifiedOn, &d.Note, &source, &updatedAt)
	if err != nil {
		return domain.ClientDefault{}, err
	}
	d.Source = domain.Source(source)
	if d.UpdatedAt, err = parseTimestamp(updatedAt); err != nil {
		return domain.ClientDefault{}, err
	}
	return d, nil
}

func scanRun(row rowScanner) (domain.Run, error) {
	var (
		r         domain.Run
		runDate   string
		spanMS    int64
		source    string
		spanKnown bool
		budgeted  bool
	)
	err := row.Scan(&r.ID, &r.Reference, &r.Title, &r.Filename, &runDate, &r.Source,
		&r.LineCount, &r.HopCount, &r.FindingCount, &spanMS, &spanKnown,
		&r.LeafCeilingBP, &r.LeafCeilingPath, &r.BudgetedBP, &budgeted, &source)
	if err != nil {
		return domain.Run{}, err
	}
	r.WorstSpanMillis = domain.Millis(spanMS)
	r.WorstSpanKnown = spanKnown
	r.BudgetDeclared = budgeted
	r.Provenance = domain.Source(source)
	// The column is TEXT with a GLOB shape check, so a stored date is parsed
	// back through the same strict parser the API boundary uses. A date that
	// does not parse is an error, not a zero date: a run dated 0001-01-01
	// because the text was unreadable is a wrong figure shown as a fact.
	if r.RunDate, err = domain.ParseDate(runDate); err != nil {
		return domain.Run{}, fmt.Errorf("stored run_date: %w", err)
	}
	return r, nil
}

// wrapNotFound turns "no rows" into the domain's not-found sentinel. A row that
// belongs to another profile produces no rows here, so it is reported as missing
// rather than as forbidden: the caller must not be able to tell the two apart.
func wrapNotFound(op string, err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, domain.ErrNotFound)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// SQLite's extended result codes for the two constraint failures that mean
// "this key is already taken". The primary-key form is listed as well as the
// unique-index form because a natural key declared as the PRIMARY KEY raises the
// other one, and a duplicate that arrives as a 500 instead of a 409 is a defect
// the caller cannot do anything about.
const (
	sqliteConstraintUnique     = 2067
	sqliteConstraintPrimaryKey = 1555
)

// isUniqueViolation reports whether err is a uniqueness failure.
func isUniqueViolation(err error) bool {
	var sqlErr *sqlitedriver.Error
	if !errors.As(err, &sqlErr) {
		return false
	}
	code := sqlErr.Code()
	return code == sqliteConstraintUnique || code == sqliteConstraintPrimaryKey
}
