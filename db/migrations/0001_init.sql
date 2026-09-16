-- Initial schema.
--
-- Shape rules this file obeys, and every later migration must too:
--   * all column definitions precede all table-level constraints (a table-level
--     constraint followed by a column definition is a parse error, which would
--     abort the rest of the script and make every later constraint test pass
--     vacuously);
--   * every table carries profile_id, and every tenant-scoped foreign key is
--     COMPOSITE. A single-column REFERENCES parent(id) does not enforce
--     tenancy;
--   * every reference-seeded table carries the provenance column verbatim and a
--     natural UNIQUE key that seed files can target;
--   * no BEGIN/COMMIT: the runner owns the transaction.
--
-- Three things SQLite makes the author decide, which a server database decides
-- for you:
--
--   * There is no BIGSERIAL. Every id here is `id INTEGER NOT NULL` with
--     `PRIMARY KEY (id)`, which makes the column an alias for the table's rowid:
--     insert without it (or with NULL) and SQLite assigns the next integer.
--     AUTOINCREMENT is deliberately NOT used. Its only effect is to stop a
--     deleted row's id being reused, and it costs a write to sqlite_sequence on
--     every insert. Nothing in this app deletes a row: a rule is retired with
--     active = 0 and a saved run is kept.
--   * There is no DATE and no TIMESTAMPTZ. A date is TEXT in strict YYYY-MM-DD
--     and a timestamp is TEXT in ISO-8601 UTC to the second. Both shapes are
--     checked with GLOB, never with LIKE: `_` is a LIKE wildcard but an ordinary
--     character to GLOB, so the familiar `'____-__-__'` form silently matches
--     nothing and the column ends up with no check at all. A GLOB check is only
--     a shape check either way, so the semantic rule (a month is 01 to 12, a day
--     is inside that month) is domain.ParseDate's, where it can be answered with
--     a 400 instead of a 500.
--   * There is no BOOLEAN. A flag is INTEGER constrained to (0, 1), which is
--     what Go's database/sql binds a bool as and scans a bool back from.

CREATE TABLE IF NOT EXISTS profiles (
    id          INTEGER NOT NULL,
    name        TEXT    NOT NULL,
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (name),
    CHECK (length(name) BETWEEN 1 AND 60),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- The FK target for everything else must exist before anything else. This is
-- the only row any migration is allowed to insert; all other data comes from
-- db/seed/.
--
-- There is no sequence to fast-forward afterwards: an INTEGER PRIMARY KEY takes
-- its next value from max(rowid), so an explicit id = 1 needs no setval.
INSERT INTO profiles (id, name) VALUES (1, 'default')
ON CONFLICT (id) DO NOTHING;

-- The rule book: what this app reports and what each finding does NOT settle.
--
-- This table is the product. The checker in backend/domain can notice a dozen
-- things about a chain file, but it reports only what this table carries an
-- active rule for, so retiring a rule here stops the findings and changing a
-- rule's tier changes how every later report is sorted and counted.
--
-- Reference-seeded, so it carries `source`. A rule somebody has edited is
-- theirs: the next version's reference seed updates the rows that are still
-- 'seed' and never touches the rest.
--
-- tier is the four-step severity axis:
--   1  the numbers typed make a stated deadline unreachable
--   2  a setting that cannot do what it appears to do
--   3  a habit worth naming, which changes none of the figures
--   4  the line is not a well-formed hop
--
-- The column is CHECKed only for tier >= 1, not for tier <= 4, on purpose. The
-- upper bound is a semantic rule about a scale this app defines, and a semantic
-- rule belongs in backend/domain where it can be answered with a message naming
-- the field. A column CHECK would answer it with a driver error instead.
--
-- leaves_open is NOT NULL and is never blank in the seed. A finding that says
-- only what is wrong invites a reader to believe it settles more than it does.
CREATE TABLE IF NOT EXISTS check_rule (
    id          INTEGER NOT NULL,
    profile_id  INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    code        TEXT    NOT NULL,
    title       TEXT    NOT NULL,
    tier        INTEGER NOT NULL,
    rationale   TEXT    NOT NULL,
    leaves_open TEXT    NOT NULL,
    active      INTEGER NOT NULL DEFAULT 1,
    source      TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, code),
    CHECK (active IN (0, 1)),
    CHECK (length(code) BETWEEN 1 AND 64),
    CHECK (length(title) BETWEEN 1 AND 200),
    CHECK (tier >= 1),
    CHECK (length(rationale) BETWEEN 1 AND 600),
    CHECK (length(leaves_open) BETWEEN 1 AND 600),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- The checker's operational settings, one row per named setting.
--
-- These are drawn from nothing. They are round numbers picked so that a report
-- stays readable and a hostile input cannot ask this program to do unbounded
-- work, and every screen labels them editable defaults with no citation.
-- Reference-seeded, so they carry provenance too.
CREATE TABLE IF NOT EXISTS analysis_setting (
    id           INTEGER NOT NULL,
    profile_id   INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    setting_key  TEXT    NOT NULL,
    label        TEXT    NOT NULL,
    unit         TEXT    NOT NULL,
    value_int    INTEGER NOT NULL,
    source       TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, setting_key),
    CHECK (length(setting_key) BETWEEN 1 AND 64),
    CHECK (length(label) BETWEEN 1 AND 120),
    CHECK (length(unit) BETWEEN 1 AND 24),
    CHECK (value_int >= 1),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- The defaults corpus: a retry or timeout setting as one named piece of
-- software's own documentation states it.
--
-- NOTHING IN THE ARITHMETIC READS THIS TABLE. No query in backend/store that
-- serves a report touches it, and domain.Analyse takes no argument that could
-- carry it. It is here so that somebody filling in a chain file has a prefilled
-- starting point beside them, and for no other reason. That separation is the
-- whole design: a row here that has gone stale — a version bumped, a page
-- rewritten — can never move a figure in a report, because no figure in a
-- report was ever computed from it. The worst it can do is show a reader a
-- value to check against their own config, which is what it is for.
--
-- Every row carries the sentence it came from, the page that sentence is on and
-- the day somebody opened that page, so it can be checked rather than believed.
-- Every screen shows them under one fixed label — see domain.DefaultsNotice.
--
-- verified_on is TEXT with NO GLOB check, unlike every other date in this file.
-- That is deliberate: the semantic rule (a month is 01 to 12) lives in
-- domain.ClientDefaultUpdate.Validate, and a shape check in the column here
-- would answer a bad date with a driver error instead of a message naming the
-- field.
CREATE TABLE IF NOT EXISTS client_default (
    id           INTEGER NOT NULL,
    profile_id   INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    code         TEXT    NOT NULL,
    component    TEXT    NOT NULL,
    setting_name TEXT    NOT NULL,
    value_text   TEXT    NOT NULL,
    doc_quote    TEXT    NOT NULL,
    doc_url      TEXT    NOT NULL,
    verified_on  TEXT    NOT NULL,
    note         TEXT    NOT NULL DEFAULT '',
    source       TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at   TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, code),
    CHECK (length(code) BETWEEN 1 AND 80),
    CHECK (length(component) BETWEEN 1 AND 80),
    CHECK (length(setting_name) BETWEEN 1 AND 120),
    CHECK (length(value_text) BETWEEN 1 AND 200),
    CHECK (length(doc_quote) BETWEEN 1 AND 1000),
    CHECK (length(doc_url) BETWEEN 1 AND 300),
    CHECK (length(verified_on) BETWEEN 1 AND 40),
    CHECK (length(note) <= 400),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- A saved run: the chain file that was read, kept verbatim, and the figures the
-- reading produced.
--
-- The file is kept because a report without the bytes it was made from cannot be
-- re-derived, and a figure nobody can re-derive is a figure that has to be taken
-- on trust.
--
-- The two ceilings are stored in basis points, as integers: 270000 is 27.00×.
-- Nothing in this app stores a multiplier or a duration as a float.
CREATE TABLE IF NOT EXISTS chain_run (
    id                INTEGER NOT NULL,
    profile_id        INTEGER NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
    reference         TEXT    NOT NULL,
    title             TEXT    NOT NULL,
    filename          TEXT    NOT NULL,
    run_date          TEXT    NOT NULL,
    source_text       TEXT    NOT NULL,
    line_count        INTEGER NOT NULL,
    hop_count         INTEGER NOT NULL,
    finding_count     INTEGER NOT NULL,
    worst_span_millis INTEGER NOT NULL DEFAULT 0,
    worst_span_known  INTEGER NOT NULL DEFAULT 1,
    leaf_ceiling_bp   INTEGER NOT NULL DEFAULT 0,
    leaf_ceiling_path TEXT    NOT NULL DEFAULT '',
    budgeted_bp       INTEGER NOT NULL DEFAULT 0,
    budget_declared   INTEGER NOT NULL DEFAULT 0,
    source            TEXT NOT NULL DEFAULT 'user' CHECK (source IN ('seed','user')),
    created_at        TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at        TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, reference),
    CHECK (length(reference) BETWEEN 1 AND 40),
    CHECK (length(title) BETWEEN 1 AND 120),
    CHECK (length(filename) BETWEEN 1 AND 200),
    CHECK (length(source_text) BETWEEN 1 AND 400000),
    CHECK (line_count >= 0),
    CHECK (hop_count >= 0),
    CHECK (finding_count >= 0),
    CHECK (worst_span_millis >= 0),
    CHECK (worst_span_known IN (0, 1)),
    CHECK (leaf_ceiling_bp >= 0),
    CHECK (length(leaf_ceiling_path) <= 400),
    CHECK (budgeted_bp >= 0),
    CHECK (budget_declared IN (0, 1)),
    -- A date is TEXT here, so the column can only check the shape. GLOB, not
    -- LIKE: `_` is not a wildcard to GLOB. Comparing two dates in this form as
    -- text is correct because a fixed-width ISO date sorts in calendar order.
    CHECK (run_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
    CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

-- One finding of one saved run.
--
-- The rule's wording, its tier and what it leaves open are copied in rather than
-- joined at read time, so a saved run keeps the words it was produced under.
-- Editing a rule changes what the NEXT run says, never what an old one said.
-- rule_code still points at the rule book, because the run has to be able to say
-- which rule it is and to follow that rule if it is renamed.
CREATE TABLE IF NOT EXISTS chain_finding (
    id          INTEGER NOT NULL,
    profile_id  INTEGER NOT NULL,
    run_id      INTEGER NOT NULL,
    finding_no  INTEGER NOT NULL,
    rule_code   TEXT    NOT NULL,
    line_no     INTEGER NOT NULL,
    tier        INTEGER NOT NULL,
    hop_path    TEXT    NOT NULL DEFAULT '',
    excerpt     TEXT    NOT NULL DEFAULT '',
    detail      TEXT    NOT NULL DEFAULT '',
    rule_title  TEXT    NOT NULL DEFAULT '',
    leaves_open TEXT    NOT NULL DEFAULT '',
    created_at  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    PRIMARY KEY (id),
    UNIQUE (profile_id, id),
    UNIQUE (profile_id, run_id, finding_no),
    FOREIGN KEY (profile_id, run_id) REFERENCES chain_run (profile_id, id) ON DELETE CASCADE,
    -- ON UPDATE CASCADE because rule_code points at a NAME, not at a surrogate
    -- id, and a name is the thing a later version renames. Without it, a v2 that
    -- renames a shipped rule code aborts its migration on every install that has
    -- saved a run mentioning that rule, and the server then refuses to start for
    -- good. ON DELETE stays RESTRICT: a rule a saved run was produced under is
    -- retired with active = 0, never removed underneath it.
    FOREIGN KEY (profile_id, rule_code) REFERENCES check_rule (profile_id, code)
        ON DELETE RESTRICT ON UPDATE CASCADE,
    CHECK (finding_no >= 1),
    CHECK (line_no >= 0),
    CHECK (tier >= 0),
    CHECK (length(rule_code) BETWEEN 1 AND 64),
    CHECK (length(hop_path) <= 400),
    CHECK (length(excerpt) <= 2000),
    CHECK (length(detail) <= 600),
    CHECK (length(rule_title) <= 200),
    CHECK (length(leaves_open) <= 600),
    CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z')
);

CREATE INDEX IF NOT EXISTS chain_run_profile_date_idx ON chain_run (profile_id, run_date DESC, id DESC);
CREATE INDEX IF NOT EXISTS chain_finding_rule_idx ON chain_finding (profile_id, rule_code);
