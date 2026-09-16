# stormcheck

Write out each hop of a call chain — its timeout, how many attempts it makes, how
it backs off — and see what the numbers add up to: the worst-case span of every
hop, every place a caller's deadline expires before its callee stops working, and
the ceiling on how many calls one request becomes.

It is one Go binary with two ways to run it. Name some files and it prints what is
in them; start it with none and it serves a JSON API on localhost. Both read the
same rule book, out of one SQLite file it makes for you.

Nothing it does opens a connection to anything outside your own machine. The
whole rule book and the whole defaults corpus are compiled into the binary.

## Run it

Read some chain files:

```
go run ./backend/cmd/server checkout.chain
```

A chain file is one hop per line, with indentation for who calls whom:

```
gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full
  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%
    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none
    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full
```

`timeout` is what the caller allows for **one** attempt; `attempts` is the total
number of tries, not the number of retries. `base`, `factor`, `cap` and `jitter`
describe the wait between attempts, and `budget` is a retry budget you declare.

One line per finding, in the shape editors and scripts already understand, with
the rule, the reason and what the finding does not settle:

```
checkout.chain:2: deadline SC-DEADLINE-INVERTED     this hop allows 8.000s for one attempt; the 2 hop(s) it calls add up to 19.650s, which is 11.650s more
        | checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%
        hop:         gateway > checkout
        rule:        A hop's per-attempt timeout is at least the worst-case spans of everything it calls, added up.
        leaves open: Whether any real request uses its whole budget, and whether this hop calls those hops one after another. The demand is their spans added up, which is the worst case only for calls made in sequence: a hop that calls them at the same time is bounded by the longest of them rather than by the sum, and a chain file has no way to say which it is. This says the numbers typed allow the caller to give up first, not that it happens on any particular day, and it says nothing about what the callee does with work still in flight.
```

and, under the findings, the working for every hop and the three headline figures
under the words they are always shown with:

```
  worst-case span   91.500s   (upper bound assuming every attempt runs to its timeout)
  leaf fan-out      27.00× at gateway > checkout > payments   (ceiling with no retry budget or circuit breaker configured)
  with the budgets  10.80× at gateway > checkout > payments   (sustained ceiling with the retry budgets declared in this file)
```

It exits `0` when nothing was found, `1` when something was, and `2` when it could
not do the job at all.

Serve the JSON API and the browser interface instead:

```
go run ./backend/cmd/server
```

The interface is built separately, by `scripts/build-web.sh`, which writes the
published page into `docs/`. The binary serves whatever has been copied into
`backend/cmd/server/webdist/`, and what is checked in there is a placeholder page
that says so, so a fresh clone serves the API and nothing else.

There is nothing to install and nothing to start first. The database is a single
file, created on the first run under your own config directory
(`~/Library/Application Support/stormcheck/stormcheck.db` on macOS,
`~/.config/stormcheck/` on Linux); `--db /some/other/path.db` puts it wherever you
like.

The server applies any unapplied migrations, applies the reference seed, and only
then does anything else. A start that cannot migrate or seed exits non-zero rather
than working against a schema it is not sure of.

To save a copy of your data, copy that file while nothing is running. There is no
import and no restore button, so this is a copy you make and keep, not a backup
the app manages.

To fill the database with sample readings for a first look:

```
go run ./backend/cmd/server --seed=demo
```

Every reading it puts there is labelled `DEMO-`, the chain files behind them are
made up, and the interface keeps a SAMPLE banner up while any of them are present.
`DEMO-` is reserved: a reading you save yourself is refused if it starts with it,
so nothing of yours is ever shown to you as made up. There is no delete — the
banner goes when you use a database file the sample rows were never applied to.

## The arithmetic

For a hop that allows `T` per attempt, makes `A` attempts, and waits
`d(1) … d(A−1)` between them:

```
span     = A × T + d(1) + … + d(A−1)
d(1)     = base,  d(k+1) = d(k) × factor,  each one held down to the cap
demand   = the spans of everything this hop calls, added up
headroom = T − demand
ceiling  = the attempts of every hop from the entry point, multiplied together
```

`demand` adds the children up, which takes a hop to call them one after another.
A hop that calls them at the same time is bounded by the longest of them instead,
and a chain file has no way to say which it is — so every finding built on
`demand` carries that under **leaves open**.

Every duration is a whole number of milliseconds and every multiplier a whole
number of basis points. Nothing has been through a floating-point number, and
every multiplication rounds **up**, because a ceiling rounded down is not a
ceiling. `explainer/index.html` works the whole thing through on the sample
chain, figure by figure.

## The rule book

`db/seed/reference.sql` is the product. It carries one row per rule, and every
row says the requirement in plain words, why it is worth naming, and what a
finding of it does **not** settle. That last field is not decoration: a finding
that says only what is wrong invites you to believe it settles more than it does,
so the sentence travels with every finding everywhere.

Severity is a four-step scale, and every step is something the arithmetic settles
from the numbers in the file:

| Tier | Meaning |
|------|---------|
| 1 | the numbers typed make a stated deadline unreachable |
| 2 | a setting that cannot do what it appears to do |
| 3 | a habit worth naming, which changes none of the figures |
| 4 | the line is not a well-formed hop |

The scale is deliberately not "how loudly some proxy will complain". That is a
claim about software this program cannot see, cannot test offline, and which
changes without notice.

The rule book is also yours. Re-grade a rule or switch it off in the interface
and that row is marked as yours, permanently: a later version can correct a rule
you never touched and will never overwrite one you chose. A detector with no rule
in the book reports nothing at all, so switching a rule off stops the findings it
explained on the very next reading.

## Values to check against

The app ships twelve rows of "commonly seen default — confirm in your own
config": a retry or timeout setting as nginx, Envoy, Istio, gRPC or the AWS SDKs
document it, with the sentence it came from, the page that sentence is on, and
the day that page was opened.

**Nothing in the arithmetic reads them.** No figure in a report was ever computed
from one, so a row that has gone out of date cannot make a report wrong — it can
only send you to the wrong page. They are prefilled fields you can correct, for
the moment when you are writing a chain file and want to know what to compare
your own configuration against.

Twelve, and not thirty. A shelf like that is worth what its worst row is worth,
and a row nobody has opened the page for is worth nothing.

## The two seed layers

`db/seed/reference.sql` is applied on every start. Each row it writes is marked
`source = 'seed'`, and the moment you change one through the app that row is
marked `source = 'user'` and the seed never touches it again.

`db/seed/demo.sql` is three sample chain files and the readings this program
produced for them, applied only under `--seed=demo`. The findings in it are not
typed out by hand: they are the checker's own output, and the test suite
re-derives them from the stored bytes on every run.

Both files are generated from one list, in `internal/genseed` and
`internal/gendemo`, which also write the copies the browser demonstration carries
— so the SQL and the Dart cannot drift apart by transcription.

## Prior art, and what this adds

stormcheck is not the first tool to do arithmetic over timeouts and retries, and
it would be dishonest to imply it. Two that exist, described in their own words:

- **`0xelitesystem/llm-timeout-budget`** — "Model your worst-case LLM request end
  to end, check it against every timeout between your code and the API, and find
  out whether streaming saves you or does nothing at all." It builds a request
  model from figures you enter, gives each layer a verdict, names which layer
  kills the request first and at what elapsed second, and has a retry
  multiplication section. It is a static page with no network traffic. Its stack
  is **linear**: an editable list of timeout layers you add, remove and reorder.
- **`paper-daemon/retry-budget-lab`** — "Estimate retry amplification, success
  probability, worst-case latency and request pressure before shipping retry
  policies." That is a wider brief than this one, and it overlaps here on two of
  its four.

What stormcheck adds to the first is the **tree** and the **per-node inversion**:
a chain is not a stack, a hop can call several hops, and the question is not only
"which layer fires first" but "which hop's own timeout is shorter than the sum of
the hops it calls, and by how much". The fan-out product falls out of the tree; it
is a consequence, not the point — three small integers multiplied is not
something anybody needed a tool for.

Where it differs from the second is that it **estimates nothing**. There is no
success probability and no request-pressure model here, because both need an
assumption about failure rates that this program has no way to get. Every figure
is exact integer arithmetic over numbers you typed, printed with the sum that
produced it and anchored to the line of the file it came from.

Both descriptions above are quoted from the projects' own pages. The first was
read in full; the second is quoted from its description and has not been run
here, so treat the comparison as what it says about itself rather than as a
review.

## It is not pitched on privacy

You type the numbers into a chain file yourself, so a chain file holds four
timeouts and some attempt counts and nothing else. There is nothing sensitive in
it to keep local, and this README will not pretend otherwise.

The program does run entirely on your machine and opens no outbound connection,
because it is a small local program and that is what those are like. That is a
consequence, not a reason to choose it.

A version that imported an nginx or Envoy configuration directly *would* have a
locality argument, because those files carry internal hostnames and ports. There
is no importer here. It was the last thing on the list and it was cut rather than
half-built, and the claim it would have supported is cut with it.

## Layout

```
backend/domain/     the parser and the arithmetic: no SQL driver, no net/http, no database/sql
backend/store/      SQLite, migrations and seeding
backend/api/        HTTP handlers, request shapes, validation
backend/cmd/server/ flags, wiring, and the command-line mode
db/migrations/      numbered SQL, forward only, applied in one transaction each
db/seed/            reference.sql and demo.sql
internal/           the two generators that write the seeds and their Dart copies
app/                the browser interface
explainer/          the page that shows how the arithmetic is done, in full
docs/               the built demonstration and its landing page
scripts/            verify.sh, test.sh, build-web.sh, check_explainer.sh
```

`scripts/verify.sh` is the gate: Go, Flutter, the built page in a real browser,
the migrations and both seeds against a throwaway SQLite file, and both
reader-facing pages. It prints `ALL VERIFY GREEN` only when every check passes.

## Honest limits

<!-- limits:start -->
- stormcheck adds up the numbers you type into a chain file. It cannot see your configuration, your services or your traffic, so it knows nothing your file does not say.
- The worst-case span is an upper bound assuming every attempt runs to its timeout. It is not a latency, not a prediction, and not an estimate of what any request will take.
- The hops under one hop are added up, which takes them to be called one after another. A hop that calls them at the same time is bounded by the longest of them and not by the sum, and a chain file has no way to say which it is.
- The leaf fan-out is the ceiling that holds when no retry budget and no circuit breaker is configured. Where you declare a budget, the second figure is a sustained ratio and not an instantaneous one.
- It reads no nginx, Envoy, Istio or gRPC configuration, and it will not tell you what any of those does with your settings.
- The values it ships for you to check against are a starting point, with the page each came from and the day that page was opened. A version or a patch can put any of them out of date, and none of them is read when a chain file is read.
- It checks the rules in its own rule book and no others, so a file it passes is a file that broke none of those rules, not a file that is correct.
- It changes nothing. There is no fix, no rewrite and no suggested configuration: it reads what you typed and tells you, and the deciding is yours.
- Your chain files and your kept readings live in one SQLite file on your own machine. Nothing here copies it anywhere, and there is no backup, so copying that file is your job.
<!-- limits:end -->

## Licence

MIT. See `LICENSE`. The sentences quoted in the defaults corpus are from the
public documentation of the software they name, and belong to their authors.
