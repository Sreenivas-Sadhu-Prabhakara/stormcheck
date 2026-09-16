-- Demo seed: three made-up chain files and the reports this app produced for
-- them, so a first run, a screenshot and the explainer's worked example have
-- something to show.
--
-- Applied ONLY when the server is started with --seed=demo, after the reference
-- seed. With no --seed=demo these tables stay empty.
--
-- Every row is self-evidently fictional: the references start with DEMO-, the
-- titles say Sample, and the interface keeps a SAMPLE marker up while any of
-- these rows are present. A demo row presented as real is a false claim.
--
-- These rows are source = 'user'. They stand for somebody's own files, not for
-- shipped defaults, so the reference seed never treats them as its own.
--
-- The findings below are not typed out by hand. They are what backend/domain's
-- checker produces for the chain file stored beside them, and
-- TestDemoSeedIsWhatTheCheckerProduces in backend/store re-derives them from the
-- stored bytes on every run: if the checker changes and this file does not, the
-- suite goes red rather than the sample quietly becoming a fiction about what
-- this app does.
--
-- Each finding's rule wording and its "leaves open" sentence are SELECTed out of
-- check_rule rather than repeated here, so the sample cannot disagree with the
-- rule book it was produced under.
--
-- This file is generated. Change the samples in internal/gendemo and run
--   go run ./internal/gendemo
-- from the repository root.

-- DEMO-0001: 4 hop(s), 10 finding(s), worst-case span 91.500s, ceiling 27.00×
INSERT INTO chain_run (profile_id, reference, title, filename, run_date, source_text,
                       line_count, hop_count, finding_count, worst_span_millis, worst_span_known,
                       leaf_ceiling_bp, leaf_ceiling_path, budgeted_bp, budget_declared, source)
VALUES (1, 'DEMO-0001', 'Sample: a made-up checkout chain', 'checkout.chain',
        '2026-01-12',
        'gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full' || char(10) ||
       '  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%' || char(10) ||
       '    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none' || char(10) ||
       '    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full' || char(10),
        4, 4, 10, 91500, 1,
        270000, 'gateway > checkout > payments', 108000, 1, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 1, 'SC-CAP-NEVER-BINDS', 1, 3,
       'gateway',
       'gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full',
       'the longest wait this hop can reach in 3 attempts is 1.000s, which is below the cap 5.000s, so the cap never applies',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-CAP-NEVER-BINDS'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 2, 'SC-RETRY-NO-BUDGET', 1, 2,
       'gateway',
       'gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full',
       'this hop makes 3 attempts and declares no retry budget; the path through it reaches 27.00× at "gateway > checkout > payments" — ceiling with no retry budget or circuit breaker configured',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-RETRY-NO-BUDGET'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 3, 'SC-CAP-NEVER-BINDS', 2, 3,
       'gateway > checkout',
       'checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%',
       'the longest wait this hop can reach in 3 attempts is 0.200s, which is below the cap 2.000s, so the cap never applies',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-CAP-NEVER-BINDS'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 4, 'SC-DEADLINE-INVERTED', 2, 1,
       'gateway > checkout',
       'checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%',
       'this hop allows 8.000s for one attempt; the 2 hop(s) it calls add up to 19.650s, which is 11.650s more',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-DEADLINE-INVERTED'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 5, 'SC-CAP-NEVER-BINDS', 3, 3,
       'gateway > checkout > payments',
       'payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none',
       'the longest wait this hop can reach in 3 attempts is 0.400s, which is below the cap 1.000s, so the cap never applies',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-CAP-NEVER-BINDS'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 6, 'SC-CHILD-OUTLIVES-CALLER', 3, 1,
       'gateway > checkout > payments',
       'payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none',
       'one full run of this hop is up to 15.600s (3 attempts of 5.000s plus 0.600s of waiting); its caller "checkout" on line 2 allows 8.000s per attempt',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-CHILD-OUTLIVES-CALLER'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 7, 'SC-NO-JITTER', 3, 3,
       'gateway > checkout > payments',
       'payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none',
       '3 attempts with jitter=none: every caller that fails at the same moment waits the same 0.200s and retries together',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-NO-JITTER'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 8, 'SC-RETRY-NO-BUDGET', 3, 2,
       'gateway > checkout > payments',
       'payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none',
       'this hop makes 3 attempts and declares no retry budget; the path through it reaches 27.00× at "gateway > checkout > payments" — ceiling with no retry budget or circuit breaker configured',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-RETRY-NO-BUDGET'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 9, 'SC-CAP-NEVER-BINDS', 4, 3,
       'gateway > checkout > ledger',
       'ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full',
       'the longest wait this hop can reach in 2 attempts is 0.050s, which is below the cap 1.000s, so the cap never applies',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-CAP-NEVER-BINDS'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 10, 'SC-RETRY-NO-BUDGET', 4, 2,
       'gateway > checkout > ledger',
       'ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full',
       'this hop makes 2 attempts and declares no retry budget; the path through it reaches 18.00× at "gateway > checkout > ledger" — ceiling with no retry budget or circuit breaker configured',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND cr.profile_id = 1 AND cr.code = 'SC-RETRY-NO-BUDGET'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

-- DEMO-0002: 2 hop(s), 0 finding(s), worst-case span 40.200s, ceiling 4.00×
INSERT INTO chain_run (profile_id, reference, title, filename, run_date, source_text,
                       line_count, hop_count, finding_count, worst_span_millis, worst_span_known,
                       leaf_ceiling_bp, leaf_ceiling_path, budgeted_bp, budget_declared, source)
VALUES (1, 'DEMO-0002', 'Sample: the same shape with nothing wrong with it', 'catalog.chain',
        '2026-01-12',
        'edge      timeout=20s attempts=2 base=200ms factor=2 jitter=full  budget=envoy:10%' || char(10) ||
       '  catalog timeout=6s  attempts=2 base=100ms factor=2 jitter=equal budget=grpc:10%' || char(10),
        2, 2, 0, 40200, 1,
        40000, 'edge > catalog', 12100, 1, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

-- DEMO-0003: 3 hop(s), 8 finding(s), worst-case span 30.000s, ceiling 8.00×
INSERT INTO chain_run (profile_id, reference, title, filename, run_date, source_text,
                       line_count, hop_count, finding_count, worst_span_millis, worst_span_known,
                       leaf_ceiling_bp, leaf_ceiling_path, budgeted_bp, budget_declared, source)
VALUES (1, 'DEMO-0003', 'Sample: a chain file typed out in a hurry', 'frontend.chain',
        '2026-01-13',
        'frontend  timeout=15s attempts=2' || char(10) ||
       '  search  timeout=4s retries=3' || char(10) ||
       '    index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none' || char(10),
        3, 3, 8, 30000, 1,
        80000, 'frontend > search > index', 0, 0, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 1, 'SC-RETRY-NO-BUDGET', 1, 2,
       'frontend',
       'frontend  timeout=15s attempts=2',
       'this hop makes 2 attempts and declares no retry budget; the path through it reaches 8.00× at "frontend > search > index" — ceiling with no retry budget or circuit breaker configured',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-RETRY-NO-BUDGET'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 2, 'SC-DEADLINE-INVERTED', 2, 1,
       'frontend > search',
       'search  timeout=4s retries=3',
       'this hop allows 4.000s for one attempt; the 1 hop(s) it calls add up to 37.500s, which is 33.500s more',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-DEADLINE-INVERTED'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 3, 'SC-W-UNKNOWN-KEY', 2, 4,
       'frontend > search',
       'search  timeout=4s retries=3',
       '"retries" is not a key this app reads; the keys are timeout, attempts, base, factor, cap, jitter and budget',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-W-UNKNOWN-KEY'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 4, 'SC-CAP-BELOW-BASE', 3, 2,
       'frontend > search > index',
       'index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none',
       'the cap 0.500s is below the base 1.000s, so every wait on this hop is 0.500s and the factor 1 changes nothing',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-CAP-BELOW-BASE'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 5, 'SC-CHILD-OUTLIVES-CALLER', 3, 1,
       'frontend > search > index',
       'index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none',
       'one full run of this hop is up to 37.500s (4 attempts of 9.000s plus 1.500s of waiting); its caller "search" on line 2 allows 4.000s per attempt',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-CHILD-OUTLIVES-CALLER'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 6, 'SC-FACTOR-FLAT', 3, 3,
       'frontend > search > index',
       'index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none',
       'factor is 1, so all 3 waits are 1.000s and the backoff never grows',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-FACTOR-FLAT'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 7, 'SC-NO-JITTER', 3, 3,
       'frontend > search > index',
       'index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none',
       '4 attempts with jitter=none: every caller that fails at the same moment waits the same 0.500s and retries together',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-NO-JITTER'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

INSERT INTO chain_finding (profile_id, run_id, finding_no, rule_code, line_no, tier,
                           hop_path, excerpt, detail, rule_title, leaves_open)
SELECT 1, r.id, 8, 'SC-RETRY-NO-BUDGET', 3, 2,
       'frontend > search > index',
       'index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none',
       'this hop makes 4 attempts and declares no retry budget; the path through it reaches 8.00× at "frontend > search > index" — ceiling with no retry budget or circuit breaker configured',
       cr.title, cr.leaves_open
  FROM chain_run r, check_rule cr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND cr.profile_id = 1 AND cr.code = 'SC-RETRY-NO-BUDGET'
ON CONFLICT (profile_id, run_id, finding_no) DO NOTHING;

