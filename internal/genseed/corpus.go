package main

import "github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"

// The corpus, in one place.
//
// db/seed/reference.sql and app/lib/data/reference_seed.dart are both written
// from these three lists, so the SQL and the Dart cannot drift apart by
// transcription. app/test/data/seed_parity_test.dart reads the SQL back and
// holds the Dart to it field by field, so a hand edit to either one is caught
// rather than shipped.

type ruleRow struct {
	code       string
	tier       int
	title      string
	rationale  string
	leavesOpen string
}

// rules is the rule book. There is one row for every code the checker can emit,
// and a test asserts both directions of that: nothing shipped that the checker
// never produces, and nothing produced that the rule book cannot explain.
//
// Every row states the requirement in plain words, why it is worth reporting,
// and — the half that matters most — what the finding does NOT settle. Nothing
// here cites anybody: these are this app's own judgments about arithmetic it
// does itself, and a citation on one would be a borrowed authority it has no
// use for.
var rules = []ruleRow{
	{domain.RuleNoFields, 4,
		"A hop line names a hop and then the settings that hop carries.",
		"The first word on a line is the hop's name and everything after it is key=value. A line with a name and nothing else carries no timeout, so nothing under it can be added up, and a line that begins with a key names no hop at all.",
		"Whether the settings were left off because the hop has none or because the line was never finished. The file does not say, so nothing is assumed in their place."},
	{domain.RuleBareField, 4,
		"Every setting on a hop line is written key=value.",
		"A word with no equals sign names no setting, so nothing on the line was read from it. Reading it as a flag on its own would invent a setting this app does not have.",
		"What the word was meant to say. It is quoted back unchanged rather than guessed at."},
	{domain.RuleUnknownKey, 4,
		"A hop line carries only the keys this app reads: timeout, attempts, base, factor, cap, jitter and budget.",
		"A key this app does not read is reported rather than ignored. A misspelled attempt=3 that was quietly dropped would produce a report built on one attempt and say nothing at all about it.",
		"Whether the key is a typo or a setting from somewhere else that this app has no arithmetic for. Either way its value was not used in any figure."},
	{domain.RuleDuplicateKey, 4,
		"A setting appears at most once on a hop line.",
		"Where a key appears twice the first value was used and the rest were not. Which of them was meant is not something the file says.",
		"Which of the two values the writer meant. The report says which one was used, so the figures can be checked either way."},
	{domain.RuleBadDuration, 4,
		"A duration is a whole number and a unit: ms, s, m or h.",
		"A bare number is ambiguous between seconds and milliseconds, and guessing which would put every figure in the report out by a factor of a thousand. A duration that cannot be read is left unset rather than approximated.",
		"What duration was meant. Nothing downstream of it was computed, so the report is silent about that hop rather than wrong about it."},
	{domain.RuleBadNumber, 4,
		"attempts, factor, jitter and budget each take one of the forms this app reads.",
		"attempts is a whole number of total tries; factor is a number with at most two decimal places; jitter is none, full, equal or decorrelated; a budget is a percentage. A value outside those forms is left unset rather than approximated.",
		"What the value was meant to be. The hop is read with that setting unset — attempts as one, no jitter stated — and the report is built on that."},
	{domain.RuleIndent, 4,
		"Indentation is spaces, and a hop is indented under the hop that calls it.",
		"The tree comes from the indentation, so a line indented under nothing is read as its own entry point rather than attached to whatever happened to precede it. A tab has no fixed width and is counted as one column.",
		"Which hop the line was meant to sit under. The shape reported is the shape the indentation gives, not the shape that was intended."},
	{domain.RuleNoTimeout, 4,
		"Every hop names a timeout.",
		"The timeout is what every figure is built from: the span, the headroom and the inversion all need it. A hop without one is left uncomputed rather than given a number, and every total that contains it is shown as an em-dash.",
		"What that hop's timeout is. Its caller's headroom is not computed at all rather than computed from a guess."},

	{domain.RuleDeadlineInverted, 1,
		"A hop's per-attempt timeout is at least the worst-case spans of everything it calls, added up.",
		"When the hops under this one can take longer than this one's timeout allows, the caller gives up while its callee is still working. The work carries on, the connection is gone, and the caller records a timeout against a request that was in progress.",
		"Whether any real request uses its whole budget, and whether this hop calls those hops one after another. The demand is their spans added up, which is the worst case only for calls made in sequence: a hop that calls them at the same time is bounded by the longest of them rather than by the sum, and a chain file has no way to say which it is. This says the numbers typed allow the caller to give up first, not that it happens on any particular day, and it says nothing about what the callee does with work still in flight."},
	{domain.RuleChildOutlives, 1,
		"One full run of a hop, its retries and waits included, fits inside its caller's per-attempt timeout.",
		"A hop's own retries multiply its worst case. Where that worst case is longer than the caller allows for one attempt, the retries after the first are attempts the caller can never wait for.",
		"Whether the retries are abandoned when the caller gives up. Some clients propagate a deadline and stop; others do not, and the file does not say which this is."},

	{domain.RuleZeroHeadroom, 2,
		"A hop's timeout leaves something over after what it calls.",
		"Where the hops it calls add up to exactly the timeout, nothing is left for this hop's own work: no queueing, no connection setup, no serialising a response. The arithmetic balances and the request does not.",
		"How much this hop's own work needs, and whether this hop calls those hops one after another. The demand is their spans added up, which is the worst case only for calls made in sequence: a hop that calls them at the same time is bounded by the longest of them rather than by the sum, and a chain file has no way to say which it is. How much this hop's own work needs is not in the file, so this says only that the remainder is zero, not how short it is."},
	{domain.RuleCapBelowBase, 2,
		"A backoff cap is at least the base delay.",
		"Where the cap is below the base, every wait is the cap: the base and the factor are both typed and neither of them does anything. The backoff is flat and the line reads as though it grows.",
		"Which of the two numbers is the mistake. Both are shown so either can be corrected."},
	{domain.RuleNoBudget, 2,
		"A hop that retries declares a retry budget, or the ceiling under it is the ceiling that holds.",
		"Attempts multiply along a path: three hops of three attempts is a ceiling of twenty-seven calls at the far end for one at the near end. A retry budget, a circuit breaker or a token bucket is what stops that ceiling being reached, and where none is declared on a hop this app has nothing to lower the figure with.",
		"Whether a budget is configured somewhere this file does not mention. This app reads only what was typed into the chain file, so a budget that exists in the real configuration and not here will not appear in the second figure."},

	{domain.RuleNoJitter, 3,
		"A hop that retries randomises its waits.",
		"With jitter=none every caller that failed at the same moment waits the same interval and retries at the same moment, so the retries arrive as a burst rather than as a trickle.",
		"Whether the callers are synchronised in the first place. One caller retrying on a fixed schedule is not a herd, and how many callers there are is not in the file."},
	{domain.RuleFactorFlat, 3,
		"A backoff factor above one is what makes a backoff grow.",
		"A factor above one is what makes each wait longer than the last. At exactly one every wait is the same as the one before it, and below one each wait is shorter, so over three or more attempts the retries arrive at a fixed interval or faster instead of backing off.",
		"Whether a flat or a shrinking interval is what was wanted. Some clients are deliberately configured that way, and this names the shape rather than judging it."},
	{domain.RuleCapNeverUsed, 3,
		"A backoff cap that no number of attempts can reach is doing nothing.",
		"The longest wait this hop can reach is below the cap it declares, so the cap never applies. It reads as a guard and is not one.",
		"Whether the cap is there for a larger attempt count somebody means to set later. The wait it would bind at is shown so that can be judged."},
}

type settingRow struct {
	key   string
	label string
	unit  string
	value int64
}

// settings are five round numbers picked so a report stays readable and a
// hostile input cannot ask this program to do unbounded work. They are drawn
// from nothing at all, and every screen labels them editable defaults with no
// citation.
var settings = []settingRow{
	{domain.SettingMaxHops, "Most hops one chain file carries", "hops", 200},
	{domain.SettingMaxFindings, "Most findings one report carries", "findings", 500},
	{domain.SettingMaxFileBytes, "Largest chain file this app will read", "bytes", 200000},
	{domain.SettingExcerptChars, "How much of a hop line is quoted back", "characters", 120},
	{domain.SettingFanoutFlagBP, "Fan-out at which an unbudgeted retry is reported", "basis points", 80000},
}

// The pages the defaults corpus quotes. They are named once so a typo in one of
// twelve rows is impossible.
const (
	urlNginxProxy    = "https://nginx.org/en/docs/http/ngx_http_proxy_module.html"
	urlNginxUpstream = "https://nginx.org/en/docs/http/ngx_http_upstream_module.html"
	urlAWSRetries    = "https://docs.aws.amazon.com/sdkref/latest/guide/feature-retry-behavior.html"
	urlEnvoyBreaker  = "https://www.envoyproxy.io/docs/envoy/latest/api-v3/config/cluster/v3/circuit_breaker.proto"
	urlIstioVS       = "https://istio.io/latest/docs/reference/config/networking/virtual-service/"
	urlGRPCRetries   = "https://github.com/grpc/proposal/blob/master/A6-client-retries.md"
)

// verifiedOn is the day every page below was opened and the sentence beside it
// copied out. It is one constant because all twelve were read on the same day,
// and it is on every row because a corpus row with no date is a row that claims
// to be true now.
const verifiedOn = "2026-09-16"

type defaultRow struct {
	code      string
	component string
	setting   string
	value     string
	quote     string
	url       string
	note      string
}

// defaults is the corpus: twelve rows, from five pieces of software, every one
// of them a page somebody opened on verifiedOn and a sentence copied off it.
//
// Twelve and not thirty. A corpus is worth what its worst row is worth, and a
// row nobody has read the page for is worth nothing at all — so this starts at
// about ten and grows only when somebody opens another page.
//
// Nothing in the arithmetic reads any of this. See the comment on client_default
// in db/migrations/0001_init.sql.
var defaults = []defaultRow{
	{"nginx.proxy_next_upstream", "nginx", "proxy_next_upstream", "error timeout",
		"proxy_next_upstream error timeout;", urlNginxProxy + "#proxy_next_upstream",
		"A request is passed to the next upstream server on an error or a timeout. That is a retry, and the client never sees it."},
	{"nginx.proxy_next_upstream_tries", "nginx", "proxy_next_upstream_tries", "0",
		"proxy_next_upstream_tries 0;", urlNginxProxy + "#proxy_next_upstream_tries",
		"Zero turns off the limit on the number of tries, so what bounds it is the number of servers in the upstream group."},
	{"nginx.proxy_connect_timeout", "nginx", "proxy_connect_timeout", "60s",
		"proxy_connect_timeout 60s;", urlNginxProxy + "#proxy_connect_timeout",
		"One of the three timeouts that together bound one upstream attempt."},
	{"nginx.proxy_read_timeout", "nginx", "proxy_read_timeout", "60s",
		"proxy_read_timeout 60s;", urlNginxProxy + "#proxy_read_timeout",
		"This one is between two successive read operations, not for the whole response."},
	{"nginx.server_max_fails", "nginx", "server ... max_fails", "1",
		"By default, the number of unsuccessful attempts is set to 1.", urlNginxUpstream + "#server",
		"How many failures mark an upstream server unavailable. The companion fail_timeout is documented on the same page as 10 seconds."},

	{"aws.retry_mode", "AWS SDKs", "retry_mode", "standard",
		"Use standard mode unless you have a specific reason to choose another mode.", urlAWSRetries,
		"Adaptive is not the default. The same page states: Adaptive mode is not recommended as a general default."},
	{"aws.max_attempts", "AWS SDKs", "max_attempts", "3",
		"A max attempts value of 3 means the SDK makes one initial request and up to two retries.", urlAWSRetries,
		"The same page notes that DynamoDB and DynamoDB Streams clients default to 4 instead."},
	{"aws.new_retries_gate", "AWS SDKs", "AWS_NEW_RETRIES_2026", "must be set to true",
		"The behavior described on this page requires opting in until it becomes the default behavior. Set AWS_NEW_RETRIES_2026=true in your environment.", urlAWSRetries,
		"Until that variable is set the SDK uses the pre-2026 behaviour, so there is no one AWS default to read off. Check which of the two your SDK version is on before typing a number."},
	{"aws.retry_quota_drain", "AWS SDKs", "retry quota (token bucket)", "drains above about 22% sustained transient failures",
		"With the default of 3 max attempts, the quota begins to drain when more than approximately 22% of requests result in sustained transient failures, or more than approximately 32% for throttling errors.", urlAWSRetries,
		"This is the mechanism that stops an unbudgeted ceiling being reached inside an AWS SDK. It is not a percentage you can type after budget= without first deciding what it means for your own traffic."},

	{"envoy.retry_budget_percent", "Envoy", "circuit_breakers.retry_budget.budget_percent", "20%",
		"This parameter is optional. Defaults to 20%.", urlEnvoyBreaker,
		"This is the kind of number budget= on a hop line takes. The same page gives min_retry_concurrency as defaulting to 3."},

	{"istio.retry_attempts", "Istio", "HTTPRetry attempts (cluster-wide default)", "2",
		"Note: the default cluster-wide retry policy, if not specified, is: attempts: 2 retryOn: 'connect-failure,refused-stream,unavailable,cancelled'", urlIstioVS,
		"The page states this as the policy that applies when a VirtualService does not specify one. Check how your Istio version counts an attempt before typing it into a chain file."},

	{"grpc.retry_throttling_floor", "gRPC", "retryThrottling", "retries stop at maxTokens / 2",
		"If token_count is less than or equal to maxTokens / 2, then RPCs will not be retried and hedged RPCs will not be sent.", urlGRPCRetries,
		"maxTokens and tokenRatio are yours to set: the page gives no default for either, so there is no number to prefill here."},
}
