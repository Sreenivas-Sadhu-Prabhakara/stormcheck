-- Reference seed: the rule book, the checker's settings and the defaults corpus.
--
-- Applied on EVERY start, inside its own transaction, after all migrations.
--
-- The provenance rule, which every statement below follows exactly:
--
--   INSERT ... VALUES (..., 'seed')
--   ON CONFLICT (<natural key>) DO UPDATE
--      SET <value columns>
--    WHERE <table>.source = 'seed';
--
-- The WHERE clause is on the TARGET TABLE's source, not EXCLUDED.source. That is
-- what makes a row somebody edited untouchable: any write through the app sets
-- source = 'user', and this statement then never reaches it again.
--
-- The DO UPDATE SET list never assigns source, and never assigns updated_at or
-- active:
--   * source, because a 'seed' row must stay 'seed' and a 'user' row is not
--     reached at all;
--   * updated_at, because it records somebody's edits, and re-applying an
--     unchanged seed must leave every value identical (the idempotency gate
--     compares values row by row, not just counts);
--   * active, because a retired rule must stay retired. The seed must not switch
--     a rule back on that somebody switched off.
--
-- THE THREE TABLES ARE THREE DIFFERENT KINDS OF THING, AND THEY ARE LABELLED
-- DIFFERENTLY BECAUSE OF IT.
--
-- check_rule is this app's own judgment about what is worth reporting. It cites
-- nothing and claims to cite nothing: the wording says what the arithmetic found
-- and what it does not settle, and every row carries the second of those as well
-- as the first.
--
-- analysis_setting is five round numbers picked so a report stays readable and a
-- hostile input cannot ask this program to do unbounded work. They are drawn
-- from nothing at all and every screen labels them editable defaults with no
-- citation.
--
-- client_default is the only table here that quotes anybody. Every row carries
-- the sentence it came from, the page that sentence is on, and the day somebody
-- opened that page -- so it can be checked rather than believed. Nothing in the
-- arithmetic ever reads this table: see the comment on it in
-- db/migrations/0001_init.sql.
--
-- This file is generated. Change the lists in internal/genseed and run
--   go run ./internal/genseed
-- from the repository root.

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-NO-FIELDS', 'A hop line names a hop and then the settings that hop carries.', 4,
        'The first word on a line is the hop''s name and everything after it is key=value. A line with a name and nothing else carries no timeout, so nothing under it can be added up, and a line that begins with a key names no hop at all.',
        'Whether the settings were left off because the hop has none or because the line was never finished. The file does not say, so nothing is assumed in their place.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-BARE-FIELD', 'Every setting on a hop line is written key=value.', 4,
        'A word with no equals sign names no setting, so nothing on the line was read from it. Reading it as a flag on its own would invent a setting this app does not have.',
        'What the word was meant to say. It is quoted back unchanged rather than guessed at.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-UNKNOWN-KEY', 'A hop line carries only the keys this app reads: timeout, attempts, base, factor, cap, jitter and budget.', 4,
        'A key this app does not read is reported rather than ignored. A misspelled attempt=3 that was quietly dropped would produce a report built on one attempt and say nothing at all about it.',
        'Whether the key is a typo or a setting from somewhere else that this app has no arithmetic for. Either way its value was not used in any figure.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-DUPLICATE-KEY', 'A setting appears at most once on a hop line.', 4,
        'Where a key appears twice the first value was used and the rest were not. Which of them was meant is not something the file says.',
        'Which of the two values the writer meant. The report says which one was used, so the figures can be checked either way.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-BAD-DURATION', 'A duration is a whole number and a unit: ms, s, m or h.', 4,
        'A bare number is ambiguous between seconds and milliseconds, and guessing which would put every figure in the report out by a factor of a thousand. A duration that cannot be read is left unset rather than approximated.',
        'What duration was meant. Nothing downstream of it was computed, so the report is silent about that hop rather than wrong about it.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-BAD-NUMBER', 'attempts, factor, jitter and budget each take one of the forms this app reads.', 4,
        'attempts is a whole number of total tries; factor is a number with at most two decimal places; jitter is none, full, equal or decorrelated; a budget is a percentage. A value outside those forms is left unset rather than approximated.',
        'What the value was meant to be. The hop is read with that setting unset — attempts as one, no jitter stated — and the report is built on that.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-INDENT', 'Indentation is spaces, and a hop is indented under the hop that calls it.', 4,
        'The tree comes from the indentation, so a line indented under nothing is read as its own entry point rather than attached to whatever happened to precede it. A tab has no fixed width and is counted as one column.',
        'Which hop the line was meant to sit under. The shape reported is the shape the indentation gives, not the shape that was intended.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-W-NO-TIMEOUT', 'Every hop names a timeout.', 4,
        'The timeout is what every figure is built from: the span, the headroom and the inversion all need it. A hop without one is left uncomputed rather than given a number, and every total that contains it is shown as an em-dash.',
        'What that hop''s timeout is. Its caller''s headroom is not computed at all rather than computed from a guess.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-DEADLINE-INVERTED', 'A hop''s per-attempt timeout is at least the worst-case spans of everything it calls, added up.', 1,
        'When the hops under this one can take longer than this one''s timeout allows, the caller gives up while its callee is still working. The work carries on, the connection is gone, and the caller records a timeout against a request that was in progress.',
        'Whether any real request uses its whole budget, and whether this hop calls those hops one after another. The demand is their spans added up, which is the worst case only for calls made in sequence: a hop that calls them at the same time is bounded by the longest of them rather than by the sum, and a chain file has no way to say which it is. This says the numbers typed allow the caller to give up first, not that it happens on any particular day, and it says nothing about what the callee does with work still in flight.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-CHILD-OUTLIVES-CALLER', 'One full run of a hop, its retries and waits included, fits inside its caller''s per-attempt timeout.', 1,
        'A hop''s own retries multiply its worst case. Where that worst case is longer than the caller allows for one attempt, the retries after the first are attempts the caller can never wait for.',
        'Whether the retries are abandoned when the caller gives up. Some clients propagate a deadline and stop; others do not, and the file does not say which this is.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-ZERO-HEADROOM', 'A hop''s timeout leaves something over after what it calls.', 2,
        'Where the hops it calls add up to exactly the timeout, nothing is left for this hop''s own work: no queueing, no connection setup, no serialising a response. The arithmetic balances and the request does not.',
        'How much this hop''s own work needs, and whether this hop calls those hops one after another. The demand is their spans added up, which is the worst case only for calls made in sequence: a hop that calls them at the same time is bounded by the longest of them rather than by the sum, and a chain file has no way to say which it is. How much this hop''s own work needs is not in the file, so this says only that the remainder is zero, not how short it is.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-CAP-BELOW-BASE', 'A backoff cap is at least the base delay.', 2,
        'Where the cap is below the base, every wait is the cap: the base and the factor are both typed and neither of them does anything. The backoff is flat and the line reads as though it grows.',
        'Which of the two numbers is the mistake. Both are shown so either can be corrected.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-RETRY-NO-BUDGET', 'A hop that retries declares a retry budget, or the ceiling under it is the ceiling that holds.', 2,
        'Attempts multiply along a path: three hops of three attempts is a ceiling of twenty-seven calls at the far end for one at the near end. A retry budget, a circuit breaker or a token bucket is what stops that ceiling being reached, and where none is declared on a hop this app has nothing to lower the figure with.',
        'Whether a budget is configured somewhere this file does not mention. This app reads only what was typed into the chain file, so a budget that exists in the real configuration and not here will not appear in the second figure.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-NO-JITTER', 'A hop that retries randomises its waits.', 3,
        'With jitter=none every caller that failed at the same moment waits the same interval and retries at the same moment, so the retries arrive as a burst rather than as a trickle.',
        'Whether the callers are synchronised in the first place. One caller retrying on a fixed schedule is not a herd, and how many callers there are is not in the file.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-FACTOR-FLAT', 'A backoff factor above one is what makes a backoff grow.', 3,
        'A factor above one is what makes each wait longer than the last. At exactly one every wait is the same as the one before it, and below one each wait is shorter, so over three or more attempts the retries arrive at a fixed interval or faster instead of backing off.',
        'Whether a flat or a shrinking interval is what was wanted. Some clients are deliberately configured that way, and this names the shape rather than judging it.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO check_rule (profile_id, code, title, tier, rationale, leaves_open, active, source)
VALUES (1, 'SC-CAP-NEVER-BINDS', 'A backoff cap that no number of attempts can reach is doing nothing.', 3,
        'The longest wait this hop can reach is below the cap it declares, so the cap never applies. It reads as a guard and is not one.',
        'Whether the cap is there for a larger attempt count somebody means to set later. The wait it would bind at is shown so that can be judged.', 1, 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title       = EXCLUDED.title,
       tier        = EXCLUDED.tier,
       rationale   = EXCLUDED.rationale,
       leaves_open = EXCLUDED.leaves_open
 WHERE check_rule.source = 'seed';

INSERT INTO analysis_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_hops', 'Most hops one chain file carries', 'hops', 200, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE analysis_setting.source = 'seed';

INSERT INTO analysis_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_findings_per_report', 'Most findings one report carries', 'findings', 500, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE analysis_setting.source = 'seed';

INSERT INTO analysis_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_file_bytes', 'Largest chain file this app will read', 'bytes', 200000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE analysis_setting.source = 'seed';

INSERT INTO analysis_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'excerpt_chars', 'How much of a hop line is quoted back', 'characters', 120, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE analysis_setting.source = 'seed';

INSERT INTO analysis_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'fanout_flag_basis_points', 'Fan-out at which an unbudgeted retry is reported', 'basis points', 80000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE analysis_setting.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'nginx.proxy_next_upstream', 'nginx', 'proxy_next_upstream', 'error timeout',
        'proxy_next_upstream error timeout;',
        'https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_next_upstream',
        '2026-09-16',
        'A request is passed to the next upstream server on an error or a timeout. That is a retry, and the client never sees it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'nginx.proxy_next_upstream_tries', 'nginx', 'proxy_next_upstream_tries', '0',
        'proxy_next_upstream_tries 0;',
        'https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_next_upstream_tries',
        '2026-09-16',
        'Zero turns off the limit on the number of tries, so what bounds it is the number of servers in the upstream group.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'nginx.proxy_connect_timeout', 'nginx', 'proxy_connect_timeout', '60s',
        'proxy_connect_timeout 60s;',
        'https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_connect_timeout',
        '2026-09-16',
        'One of the three timeouts that together bound one upstream attempt.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'nginx.proxy_read_timeout', 'nginx', 'proxy_read_timeout', '60s',
        'proxy_read_timeout 60s;',
        'https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_read_timeout',
        '2026-09-16',
        'This one is between two successive read operations, not for the whole response.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'nginx.server_max_fails', 'nginx', 'server ... max_fails', '1',
        'By default, the number of unsuccessful attempts is set to 1.',
        'https://nginx.org/en/docs/http/ngx_http_upstream_module.html#server',
        '2026-09-16',
        'How many failures mark an upstream server unavailable. The companion fail_timeout is documented on the same page as 10 seconds.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'aws.retry_mode', 'AWS SDKs', 'retry_mode', 'standard',
        'Use standard mode unless you have a specific reason to choose another mode.',
        'https://docs.aws.amazon.com/sdkref/latest/guide/feature-retry-behavior.html',
        '2026-09-16',
        'Adaptive is not the default. The same page states: Adaptive mode is not recommended as a general default.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'aws.max_attempts', 'AWS SDKs', 'max_attempts', '3',
        'A max attempts value of 3 means the SDK makes one initial request and up to two retries.',
        'https://docs.aws.amazon.com/sdkref/latest/guide/feature-retry-behavior.html',
        '2026-09-16',
        'The same page notes that DynamoDB and DynamoDB Streams clients default to 4 instead.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'aws.new_retries_gate', 'AWS SDKs', 'AWS_NEW_RETRIES_2026', 'must be set to true',
        'The behavior described on this page requires opting in until it becomes the default behavior. Set AWS_NEW_RETRIES_2026=true in your environment.',
        'https://docs.aws.amazon.com/sdkref/latest/guide/feature-retry-behavior.html',
        '2026-09-16',
        'Until that variable is set the SDK uses the pre-2026 behaviour, so there is no one AWS default to read off. Check which of the two your SDK version is on before typing a number.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'aws.retry_quota_drain', 'AWS SDKs', 'retry quota (token bucket)', 'drains above about 22% sustained transient failures',
        'With the default of 3 max attempts, the quota begins to drain when more than approximately 22% of requests result in sustained transient failures, or more than approximately 32% for throttling errors.',
        'https://docs.aws.amazon.com/sdkref/latest/guide/feature-retry-behavior.html',
        '2026-09-16',
        'This is the mechanism that stops an unbudgeted ceiling being reached inside an AWS SDK. It is not a percentage you can type after budget= without first deciding what it means for your own traffic.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'envoy.retry_budget_percent', 'Envoy', 'circuit_breakers.retry_budget.budget_percent', '20%',
        'This parameter is optional. Defaults to 20%.',
        'https://www.envoyproxy.io/docs/envoy/latest/api-v3/config/cluster/v3/circuit_breaker.proto',
        '2026-09-16',
        'This is the kind of number budget= on a hop line takes. The same page gives min_retry_concurrency as defaulting to 3.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'istio.retry_attempts', 'Istio', 'HTTPRetry attempts (cluster-wide default)', '2',
        'Note: the default cluster-wide retry policy, if not specified, is: attempts: 2 retryOn: ''connect-failure,refused-stream,unavailable,cancelled''',
        'https://istio.io/latest/docs/reference/config/networking/virtual-service/',
        '2026-09-16',
        'The page states this as the policy that applies when a VirtualService does not specify one. Check how your Istio version counts an attempt before typing it into a chain file.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

INSERT INTO client_default (profile_id, code, component, setting_name, value_text,
                            doc_quote, doc_url, verified_on, note, source)
VALUES (1, 'grpc.retry_throttling_floor', 'gRPC', 'retryThrottling', 'retries stop at maxTokens / 2',
        'If token_count is less than or equal to maxTokens / 2, then RPCs will not be retried and hedged RPCs will not be sent.',
        'https://github.com/grpc/proposal/blob/master/A6-client-retries.md',
        '2026-09-16',
        'maxTokens and tokenRatio are yours to set: the page gives no default for either, so there is no number to prefill here.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET component    = EXCLUDED.component,
       setting_name = EXCLUDED.setting_name,
       value_text   = EXCLUDED.value_text,
       doc_quote    = EXCLUDED.doc_quote,
       doc_url      = EXCLUDED.doc_url,
       verified_on  = EXCLUDED.verified_on,
       note         = EXCLUDED.note
 WHERE client_default.source = 'seed';

