/// The arithmetic, ported to Dart.
///
/// This is the one deliberate duplication in the app. The browser
/// demonstration has no Go service to ask, so it needs the same computation on
/// this side; everything else — the screens, the wording, the labels — is
/// shared. test/domain/analyse_test.dart runs the same fixtures the Go tests
/// run and asserts the same figures, so the two cannot drift apart without a
/// test going red.
///
/// Every figure is an integer count of milliseconds or of basis points, exactly
/// as on the Go side. Dart's `int` is 64-bit where this runs natively and is a
/// double on the web, so every product below is clamped well inside 2^53 and
/// nothing here divides without flooring — a figure that came out of a float is
/// a figure nobody can reproduce on paper.
library;

import 'models.dart';

/// One basis-point multiplier of 1.00.
const int oneTimes = 10000;

/// The largest multiplier this app carries: one million times.
const int maxTimesBP = 1000000 * oneTimes;

/// The longest single duration a hop may carry: one day.
const int maxMillis = 24 * 60 * 60 * 1000;

/// The most attempts one hop may declare.
const int maxAttempts = 1000;

/// The largest retry budget, as a whole percentage.
const int maxBudgetPercent = 1000;

/// The rule codes this app can report. They are the same strings as
/// backend/domain's, and a rule with no active row in the rule book reports
/// nothing at all.
class RuleCodes {
  const RuleCodes._();

  static const String noFields = 'SC-W-NO-FIELDS';
  static const String bareField = 'SC-W-BARE-FIELD';
  static const String unknownKey = 'SC-W-UNKNOWN-KEY';
  static const String duplicateKey = 'SC-W-DUPLICATE-KEY';
  static const String badDuration = 'SC-W-BAD-DURATION';
  static const String badNumber = 'SC-W-BAD-NUMBER';
  static const String indent = 'SC-W-INDENT';
  static const String noTimeout = 'SC-W-NO-TIMEOUT';
  static const String deadlineInverted = 'SC-DEADLINE-INVERTED';
  static const String childOutlives = 'SC-CHILD-OUTLIVES-CALLER';
  static const String zeroHeadroom = 'SC-ZERO-HEADROOM';
  static const String capBelowBase = 'SC-CAP-BELOW-BASE';
  static const String noBudget = 'SC-RETRY-NO-BUDGET';
  static const String noJitter = 'SC-NO-JITTER';
  static const String factorFlat = 'SC-FACTOR-FLAT';
  static const String capNeverBinds = 'SC-CAP-NEVER-BINDS';

  static const List<String> all = <String>[
    noFields,
    bareField,
    unknownKey,
    duplicateKey,
    badDuration,
    badNumber,
    indent,
    noTimeout,
    deadlineInverted,
    childOutlives,
    zeroHeadroom,
    capBelowBase,
    noBudget,
    noJitter,
    factorFlat,
    capNeverBinds,
  ];
}

/// Renders a duration as seconds to three decimal places. Three decimals is
/// exactly a millisecond, so nothing is rounded away.
String formatMillis(int m) {
  final sign = m < 0 ? '-' : '';
  final v = m.abs();
  final whole = v ~/ 1000;
  final rest = (v % 1000).toString().padLeft(3, '0');
  return '$sign$whole.${rest}s';
}

/// Renders a basis-point multiplier as a factor to two decimal places.
String formatTimes(int bp) {
  final sign = bp < 0 ? '-' : '';
  final v = bp.abs();
  final whole = v ~/ oneTimes;
  final hundredths = ((v % oneTimes) ~/ 100).toString().padLeft(2, '0');
  return '$sign$whole.$hundredths×';
}

/// Renders a count of hundredths as the shortest exact decimal.
String formatHundredths(int h) {
  final whole = h ~/ 100;
  final rest = h % 100;
  if (rest == 0) return '$whole';
  if (rest % 10 == 0) return '$whole.${rest ~/ 10}';
  return '$whole.${rest.toString().padLeft(2, '0')}';
}

/// Multiplies two basis-point multipliers, rounding UP and clamping.
///
/// Rounding up is not a style choice: these are ceilings, and a ceiling rounded
/// down is not one.
({int value, bool clamped}) multiplyTimes(int a, int b) {
  if (a <= 0 || b <= 0) return (value: 0, clamped: false);
  if (a > maxTimesBP * oneTimes ~/ b) return (value: maxTimesBP, clamped: true);
  final product = a * b;
  var out = product ~/ oneTimes;
  if (product % oneTimes != 0) out++;
  if (out > maxTimesBP) return (value: maxTimesBP, clamped: true);
  return (value: out, clamped: false);
}

/// A duration written as a whole number and a unit: 250ms, 30s, 2m, 1h.
///
/// Returns null when it cannot be read. Nothing guesses: a bare number is
/// ambiguous between seconds and milliseconds, and guessing would put every
/// figure out by a factor of a thousand.
int? parseMillis(String raw) {
  final text = raw.trim();
  if (text.isEmpty) return null;
  const units = <String, int>{
    'ms': 1,
    'h': 60 * 60 * 1000,
    'm': 60 * 1000,
    's': 1000,
  };
  for (final entry in units.entries) {
    if (!text.endsWith(entry.key)) continue;
    final digits = text.substring(0, text.length - entry.key.length);
    if (digits.isEmpty || !_allDigits(digits)) return null;
    final n = int.tryParse(digits);
    if (n == null) return null;
    final total = n * entry.value;
    if (total < 0 || total > maxMillis) return null;
    return total;
  }
  return null;
}

/// A decimal with at most two places, as an integer count of hundredths.
int? parseHundredths(String raw) {
  final text = raw.trim();
  if (text.isEmpty) return null;
  final dot = text.indexOf('.');
  final whole = dot < 0 ? text : text.substring(0, dot);
  if (whole.isEmpty || !_allDigits(whole)) return null;
  final w = int.tryParse(whole);
  if (w == null || w > 1000) return null;
  if (dot < 0) return w * 100;
  var frac = text.substring(dot + 1);
  if (frac.isEmpty || frac.length > 2 || !_allDigits(frac)) return null;
  if (frac.length == 1) frac = '${frac}0';
  final f = int.tryParse(frac);
  if (f == null) return null;
  return w * 100 + f;
}

bool _allDigits(String s) {
  if (s.isEmpty) return false;
  for (final c in s.codeUnits) {
    if (c < 0x30 || c > 0x39) return false;
  }
  return true;
}

/// How a delay is randomised before a retry.
class Jitter {
  const Jitter._();

  /// The line said nothing about jitter. Separate from [none] on purpose: a hop
  /// that does not mention it has not told this app whether it randomises, and
  /// saying "no jitter" about it would be a claim about a configuration nobody
  /// typed.
  static const String unstated = '';
  static const String none = 'none';
  static const String full = 'full';
  static const String equal = 'equal';
  static const String decorrelated = 'decorrelated';

  static bool valid(String s) =>
      s == none || s == full || s == equal || s == decorrelated;

  /// Whether this mode's longest possible delay is the cap rather than the
  /// computed delay. Only decorrelated jitter is drawn from a range held down
  /// only by the cap; the others lower the average and leave the worst case
  /// where it was.
  static bool upperBoundIsCap(String s) => s == decorrelated;
}

/// One hop, exactly as one line of a chain file states it.
class Hop {
  Hop({required this.line, required this.indent, required this.raw});

  String name = '';
  final int line;
  final int indent;
  int depth = 0;
  final String raw;

  int timeoutMillis = 0;
  int attempts = 1;
  int baseMillis = 0;
  int factor = 100;
  int capMillis = 0;
  String jitter = Jitter.unstated;
  String budgetKind = '';
  int budgetPercent = -1;
  bool usable = false;

  Hop? parent;
  final List<Hop> children = <Hop>[];

  bool get hasBudget => budgetPercent >= 0;
  bool get isLeaf => children.isEmpty;

  /// The most one request can become under the declared budget, in basis
  /// points: 20% is 1.20×.
  int get budgetMultiplierBP => oneTimes + budgetPercent * 100;

  String get path {
    final parts = <String>[];
    for (Hop? n = this; n != null; n = n.parent) {
      parts.add(n.name);
    }
    return parts.reversed.join(' > ');
  }
}

/// One problem with one line, before any arithmetic is attempted.
class ParseIssue {
  const ParseIssue(this.line, this.code, this.detail);
  final int line;
  final String code;
  final String detail;
}

/// A parsed chain file.
class Chain {
  Chain(this.filename);
  final String filename;
  List<String> lines = <String>[];
  final List<Hop> roots = <Hop>[];
  final List<Hop> hops = <Hop>[];
  final List<ParseIssue> issues = <ParseIssue>[];
  bool truncated = false;
}

/// The settings the checker reads.
class CheckSettings {
  const CheckSettings({
    this.maxHops = 200,
    this.maxFindings = 500,
    this.maxFileBytes = 200000,
    this.excerptChars = 120,
    this.fanoutFlagBP = 8 * oneTimes,
  });

  final int maxHops;
  final int maxFindings;
  final int maxFileBytes;
  final int excerptChars;
  final int fanoutFlagBP;

  /// Resolves the stored rows into the values the checker needs. An unknown key
  /// is ignored and a missing one falls back, so a partly seeded database still
  /// produces a report rather than an error.
  factory CheckSettings.from(List<Setting> settings) {
    const fallback = CheckSettings();
    var hops = fallback.maxHops;
    var findings = fallback.maxFindings;
    var bytes = fallback.maxFileBytes;
    var excerpt = fallback.excerptChars;
    var fanout = fallback.fanoutFlagBP;
    for (final s in settings) {
      if (s.valueInt < 1) continue;
      switch (s.key) {
        case SettingKeys.maxHops:
          hops = s.valueInt;
        case SettingKeys.maxFindings:
          findings = s.valueInt;
        case SettingKeys.maxFileBytes:
          bytes = s.valueInt;
        case SettingKeys.excerptChars:
          excerpt = s.valueInt;
        case SettingKeys.fanoutFlagBP:
          fanout = s.valueInt;
      }
    }
    return CheckSettings(
      maxHops: hops,
      maxFindings: findings,
      maxFileBytes: bytes,
      excerptChars: excerpt,
      fanoutFlagBP: fanout,
    );
  }
}

const Set<String> _hopKeys = <String>{
  'timeout',
  'attempts',
  'base',
  'factor',
  'cap',
  'jitter',
  'budget',
};

/// Reads a chain file.
///
/// It never throws: a file with unreadable lines is still a file worth
/// reporting on, and every problem comes back anchored to the line it is on.
/// What it will not do is guess — a hop whose timeout it could not read is
/// marked unusable rather than given a number.
Chain parseChain(String src, String filename, CheckSettings settings) {
  final c = Chain(filename);
  c.lines = _splitLines(src);

  final stack = <({int indent, Hop hop})>[];

  for (var i = 0; i < c.lines.length; i++) {
    final lineNo = i + 1;
    final trimmedRight = c.lines[i].replaceFirst(RegExp(r'[ \t\r]+$'), '');
    if (trimmedRight.trim().isEmpty) continue;
    if (trimmedRight.trim().startsWith('#')) continue;
    if (c.hops.length >= settings.maxHops) {
      c.truncated = true;
      break;
    }

    var indent = 0;
    var tabbed = false;
    while (indent < trimmedRight.length &&
        (trimmedRight[indent] == ' ' || trimmedRight[indent] == '\t')) {
      if (trimmedRight[indent] == '\t') tabbed = true;
      indent++;
    }
    final body = trimmedRight.substring(indent);
    if (tabbed) {
      c.issues.add(
        ParseIssue(
          lineNo,
          RuleCodes.indent,
          'this line is indented with a tab; a tab has no fixed width, so read '
          'it as one column and use spaces instead',
        ),
      );
    }

    final hop = Hop(line: lineNo, indent: indent, raw: trimmedRight.trim());
    final fields = body
        .split(RegExp(r'\s+'))
        .where((f) => f.isNotEmpty)
        .toList();
    if (fields.isEmpty) continue;
    hop.name = fields.first;
    if (hop.name.contains('=')) {
      c.issues.add(
        ParseIssue(
          lineNo,
          RuleCodes.noFields,
          'this line begins with "${fields.first}"; a hop line begins with the '
          "hop's name",
        ),
      );
      continue;
    }
    if (fields.length == 1) {
      c.issues.add(
        ParseIssue(
          lineNo,
          RuleCodes.noFields,
          'hop "${hop.name}" carries no settings at all; at least a timeout is '
          'needed to compute anything',
        ),
      );
    }

    _parseFields(c, hop, fields.skip(1));

    if (hop.timeoutMillis <= 0) {
      hop.usable = false;
      c.issues.add(
        ParseIssue(
          lineNo,
          RuleCodes.noTimeout,
          'hop "${hop.name}" names no timeout, so nothing below it can be '
          'added up',
        ),
      );
    } else {
      hop.usable = true;
    }

    while (stack.isNotEmpty && stack.last.indent >= indent) {
      stack.removeLast();
    }
    if (stack.isEmpty) {
      if (indent != 0) {
        c.issues.add(
          ParseIssue(
            lineNo,
            RuleCodes.indent,
            'hop "${hop.name}" is indented $indent column(s) but nothing above '
            'it is shallower, so it is read as a caller of its own',
          ),
        );
      }
      hop.depth = 0;
      c.roots.add(hop);
    } else {
      final parent = stack.last.hop;
      hop.parent = parent;
      hop.depth = parent.depth + 1;
      parent.children.add(hop);
    }
    stack.add((indent: indent, hop: hop));
    c.hops.add(hop);
  }

  c.issues.sort((a, b) => a.line.compareTo(b.line));
  return c;
}

void _parseFields(Chain c, Hop hop, Iterable<String> fields) {
  final seen = <String>{};
  for (final field in fields) {
    final eq = field.indexOf('=');
    if (eq < 0) {
      c.issues.add(
        ParseIssue(
          hop.line,
          RuleCodes.bareField,
          '"$field" is not key=value, so nothing on this line was read from it',
        ),
      );
      continue;
    }
    final key = field.substring(0, eq).toLowerCase();
    final value = field.substring(eq + 1);
    if (!_hopKeys.contains(key)) {
      c.issues.add(
        ParseIssue(
          hop.line,
          RuleCodes.unknownKey,
          '"$key" is not a key this app reads; the keys are timeout, attempts, '
          'base, factor, cap, jitter and budget',
        ),
      );
      continue;
    }
    if (seen.contains(key)) {
      c.issues.add(
        ParseIssue(
          hop.line,
          RuleCodes.duplicateKey,
          '$key appears more than once on this line; the first one was used and '
          'the rest were not',
        ),
      );
      continue;
    }
    seen.add(key);

    switch (key) {
      case 'timeout':
        final ms = parseMillis(value);
        if (ms == null) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badDuration,
              'timeout: ${_durationProblem(value)}',
            ),
          );
          continue;
        }
        hop.timeoutMillis = ms;
      case 'base':
        final ms = parseMillis(value);
        if (ms == null) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badDuration,
              'base: ${_durationProblem(value)}',
            ),
          );
          continue;
        }
        hop.baseMillis = ms;
      case 'cap':
        final ms = parseMillis(value);
        if (ms == null) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badDuration,
              'cap: ${_durationProblem(value)}',
            ),
          );
          continue;
        }
        hop.capMillis = ms;
      case 'attempts':
        final n = int.tryParse(value);
        if (n == null || n < 1) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badNumber,
              'attempts is a whole number of total tries, 1 or more; got "$value"',
            ),
          );
          continue;
        }
        if (n > maxAttempts) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badNumber,
              'attempts above $maxAttempts is not something this app carries; '
              'got "$value"',
            ),
          );
          continue;
        }
        hop.attempts = n;
      case 'factor':
        final h = parseHundredths(value);
        if (h == null) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badNumber,
              'factor: a factor is a number like 2 or 1.5; got "$value"',
            ),
          );
          continue;
        }
        hop.factor = h;
      case 'jitter':
        final mode = value.toLowerCase();
        if (!Jitter.valid(mode)) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badNumber,
              'jitter is none, full, equal or decorrelated; got "$value"',
            ),
          );
          continue;
        }
        hop.jitter = mode;
      case 'budget':
        final colon = value.indexOf(':');
        var kind = colon < 0
            ? 'declared'
            : value.substring(0, colon).toLowerCase().trim();
        final pct = colon < 0
            ? value.trim()
            : value.substring(colon + 1).trim();
        if (kind.isEmpty) kind = 'declared';
        if (!pct.endsWith('%')) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badNumber,
              'budget: a budget is a percentage, as in envoy:20%; got "$value"',
            ),
          );
          continue;
        }
        final n = int.tryParse(pct.substring(0, pct.length - 1));
        if (n == null || n < 0 || n > maxBudgetPercent) {
          c.issues.add(
            ParseIssue(
              hop.line,
              RuleCodes.badNumber,
              'budget: a budget is a whole percentage, as in envoy:20%; got "$value"',
            ),
          );
          continue;
        }
        hop.budgetKind = kind;
        hop.budgetPercent = n;
    }
  }
}

String _durationProblem(String value) {
  if (value.trim().isEmpty) {
    return 'a duration is a whole number and a unit, like 250ms or 30s; got an '
        'empty value';
  }
  if (!RegExp(r'(ms|s|m|h)$').hasMatch(value.trim())) {
    return 'a duration needs a unit — ms, s, m or h — as in 250ms or 30s; got '
        '"$value"';
  }
  return 'a duration is a whole number and a unit, like 250ms or 30s; got "$value"';
}

List<String> _splitLines(String src) {
  if (src.isEmpty) return <String>[];
  var body = src;
  if (body.endsWith('\n')) body = body.substring(0, body.length - 1);
  return body
      .split('\n')
      .map((l) => l.endsWith('\r') ? l.substring(0, l.length - 1) : l)
      .toList();
}

/// The wait before each retry, longest possible in every case.
List<int> backoffDelays(Hop h) {
  if (h.attempts <= 1) return <int>[];
  final out = <int>[];
  var raw = h.baseMillis;
  for (var k = 0; k < h.attempts - 1; k++) {
    if (k > 0) {
      var next = (raw * h.factor + 99) ~/ 100;
      if (next > maxMillis) next = maxMillis;
      raw = next;
    }
    var d = raw;
    if (Jitter.upperBoundIsCap(h.jitter) && h.capMillis > 0) {
      d = h.capMillis;
    } else if (h.capMillis > 0 && d > h.capMillis) {
      d = h.capMillis;
    }
    out.add(d);
  }
  return out;
}

/// How many waits [_factorFlatDetail] writes out before it marks a cut. A hop may
/// declare up to [maxAttempts] attempts, and a finding that prints 999 durations
/// is a finding nobody reads.
const int maxDelaysListed = 6;

/// What a factor of one or less does to the waits.
///
/// Built from the node's own delays — the very numbers the working under the
/// findings prints — so the sentence and the arithmetic cannot disagree. A
/// factor BELOW one does not hold every wait at the base: it shrinks them, and
/// saying otherwise would be contradicted by the derivation in the same report.
/// This mirrors factorFlatDetail in backend/domain/analyse.go.
String _factorFlatDetail(Hop h, _Node n) {
  final List<int> waits = n.delays;
  if (waits.isEmpty) {
    return 'factor is ${formatHundredths(h.factor)}, so the waits between '
        'attempts do not grow';
  }
  final bool flat = waits.every((int d) => d == waits.first);
  if (flat) {
    return 'factor is ${formatHundredths(h.factor)}, so all ${waits.length} '
        'waits are ${formatMillis(waits.first)} and the backoff never grows';
  }
  return 'factor is ${formatHundredths(h.factor)}, so no wait is longer than '
      'the one before it: ${_formatDelayList(waits, maxDelaysListed)} \u2014 the '
      'backoff shrinks instead of growing';
}

/// Writes the waits out, marking a cut rather than showing a shortened list as
/// if it were the whole one.
String _formatDelayList(List<int> ds, int limit) {
  if (limit < 2 || ds.length <= limit) {
    return ds.map(formatMillis).join(', ');
  }
  final List<String> parts = <String>[
    for (int i = 0; i < limit - 1; i++) formatMillis(ds[i]),
    '\u2026',
    formatMillis(ds[ds.length - 1]),
  ];
  return parts.join(', ');
}

List<int> _uncappedDelays(Hop h) {
  if (h.attempts <= 1) return <int>[];
  final out = <int>[];
  var raw = h.baseMillis;
  for (var k = 0; k < h.attempts - 1; k++) {
    if (k > 0) {
      var next = (raw * h.factor + 99) ~/ 100;
      if (next > maxMillis) next = maxMillis;
      raw = next;
    }
    out.add(raw);
  }
  return out;
}

class _Node {
  _Node(this.hop);
  final Hop hop;
  int attemptsTotal = 0;
  List<int> delays = <int>[];
  int retryDelay = 0;
  int span = 0;
  bool spanKnown = false;
  int demand = 0;
  bool demandKnown = false;
  int headroom = 0;
  bool headroomKnown = false;
  int ceilingBP = 0;
  bool ceilingHit = false;
  int budgetedBP = 0;
  bool budgetedHit = false;
  int subtreeCeilingBP = 0;
}

/// Reads a chain file and reports on it.
///
/// It takes the rule book and the settings, and nothing else. It never reads
/// the defaults corpus: every number below comes from the text passed in.
Report analyse(
  String src,
  String filename,
  List<Rule> rules,
  CheckSettings settings,
) {
  final active = <String, Rule>{
    for (final r in rules)
      if (r.active) r.code: r,
  };

  if (src.length > settings.maxFileBytes) {
    return Report(
      filename: filename,
      lineCount: 0,
      hopCount: 0,
      hops: const <HopResult>[],
      findings: const <Finding>[],
      worstSpanDisplay: Labels.unknown,
      worstSpanKnown: false,
      spanLabel: Labels.span,
      leafCeilingDisplay: formatTimes(0),
      leafCeilingPath: '',
      ceilingLabel: Labels.ceiling,
      ceilingClamped: false,
      budgetedDisplay: Labels.unknown,
      budgetedPath: '',
      budgetedLabel: Labels.budgeted,
      budgetedClamped: false,
      budgetDeclared: false,
      noBudgetNote: Labels.noBudget,
      empty: false,
      singleHop: false,
      note:
          'this file is ${src.length} bytes and the limit is '
          '${settings.maxFileBytes}, so it was not read',
      truncated: false,
      truncatedAt: 0,
      tooLarge: true,
      rulesInForce: active.length,
    );
  }

  final chain = parseChain(src, filename, settings);

  if (chain.hops.isEmpty) {
    return Report(
      filename: filename,
      lineCount: chain.lines.length,
      hopCount: 0,
      hops: const <HopResult>[],
      findings: _issueFindings(chain, active, settings, const <_Node>[]),
      worstSpanDisplay: Labels.unknown,
      worstSpanKnown: false,
      spanLabel: Labels.span,
      leafCeilingDisplay: formatTimes(0),
      leafCeilingPath: '',
      ceilingLabel: Labels.ceiling,
      ceilingClamped: false,
      budgetedDisplay: Labels.unknown,
      budgetedPath: '',
      budgetedLabel: Labels.budgeted,
      budgetedClamped: false,
      budgetDeclared: false,
      noBudgetNote: Labels.noBudget,
      empty: true,
      singleHop: false,
      note:
          'no hop lines were read from this file, so there is nothing to add up',
      truncated: false,
      truncatedAt: 0,
      tooLarge: false,
      rulesInForce: active.length,
    );
  }

  final nodes = _computeNodes(chain);
  final byHop = <Hop, _Node>{for (final n in nodes) n.hop: n};

  var worstSpan = 0;
  var worstSpanKnown = true;
  for (final root in chain.roots) {
    final n = byHop[root]!;
    if (!n.spanKnown) {
      worstSpanKnown = false;
      continue;
    }
    if (n.span > worstSpan) worstSpan = n.span;
  }

  var leafCeiling = 0;
  var leafPath = '';
  var ceilingClamped = false;
  var budgetedCeiling = 0;
  var budgetedPath = '';
  var budgetedClamped = false;
  var budgetDeclared = false;
  for (final n in nodes) {
    if (n.hop.hasBudget) budgetDeclared = true;
    if (!n.hop.isLeaf) continue;
    if (n.ceilingBP > leafCeiling) {
      leafCeiling = n.ceilingBP;
      leafPath = n.hop.path;
      ceilingClamped = n.ceilingHit;
    }
    if (n.budgetedBP > budgetedCeiling) {
      budgetedCeiling = n.budgetedBP;
      budgetedPath = n.hop.path;
      budgetedClamped = n.budgetedHit;
    }
  }
  if (!budgetDeclared) {
    budgetedCeiling = 0;
    budgetedPath = '';
    budgetedClamped = false;
  }

  var findings = _issueFindings(chain, active, settings, nodes);
  findings.sort((a, b) {
    if (a.line != b.line) return a.line.compareTo(b.line);
    return a.ruleCode.compareTo(b.ruleCode);
  });
  var truncated = false;
  var truncatedAt = 0;
  if (settings.maxFindings > 0 && findings.length > settings.maxFindings) {
    truncated = true;
    truncatedAt = settings.maxFindings;
    findings = findings.sublist(0, settings.maxFindings);
  }
  findings = <Finding>[
    for (var i = 0; i < findings.length; i++)
      Finding(
        findingNo: i + 1,
        ruleCode: findings[i].ruleCode,
        line: findings[i].line,
        tier: findings[i].tier,
        tierLabel: findings[i].tierLabel,
        hopPath: findings[i].hopPath,
        excerpt: findings[i].excerpt,
        detail: findings[i].detail,
        ruleTitle: findings[i].ruleTitle,
        leavesOpen: findings[i].leavesOpen,
      ),
  ];

  final singleHop = chain.hops.length == 1;
  return Report(
    filename: filename,
    lineCount: chain.lines.length,
    hopCount: chain.hops.length,
    hops: nodes.map(_hopResult).toList(),
    findings: findings,
    worstSpanDisplay: worstSpanKnown ? formatMillis(worstSpan) : Labels.unknown,
    worstSpanKnown: worstSpanKnown,
    spanLabel: Labels.span,
    leafCeilingDisplay: formatTimes(leafCeiling),
    leafCeilingPath: leafPath,
    ceilingLabel: Labels.ceiling,
    ceilingClamped: ceilingClamped,
    budgetedDisplay: budgetDeclared
        ? formatTimes(budgetedCeiling)
        : Labels.unknown,
    budgetedPath: budgetedPath,
    budgetedLabel: Labels.budgeted,
    budgetedClamped: budgetedClamped,
    budgetDeclared: budgetDeclared,
    noBudgetNote: Labels.noBudget,
    empty: false,
    singleHop: singleHop,
    note: singleHop
        ? 'this file names one hop and nothing under it, so there is no caller '
              'deadline that could expire first'
        : '',
    truncated: truncated,
    truncatedAt: truncatedAt,
    tooLarge: false,
    rulesInForce: active.length,
  );
}

List<_Node> _computeNodes(Chain chain) {
  final out = <_Node>[for (final h in chain.hops) _Node(h)];
  final byHop = <Hop, _Node>{for (final n in out) n.hop: n};

  for (final n in out) {
    n.delays = backoffDelays(n.hop);
    n.retryDelay = n.delays.fold(0, (a, b) => a + b);
    if (n.hop.usable) {
      n.attemptsTotal = n.hop.attempts * n.hop.timeoutMillis;
      n.span = n.attemptsTotal + n.retryDelay;
      n.spanKnown = true;
    }
  }

  for (final n in out) {
    if (n.hop.children.isEmpty) {
      n.demandKnown = true;
      continue;
    }
    var known = true;
    var total = 0;
    for (final c in n.hop.children) {
      final cn = byHop[c]!;
      if (!cn.spanKnown) {
        known = false;
        continue;
      }
      total += cn.span;
    }
    n.demandKnown = known;
    if (known) {
      n.demand = total;
      if (n.hop.usable) {
        n.headroom = n.hop.timeoutMillis - total;
        n.headroomKnown = true;
      }
    }
  }

  void walk(Hop h, int ceiling, int budgeted) {
    final attemptBP = h.attempts * oneTimes;
    final c = multiplyTimes(ceiling, attemptBP);
    var effective = attemptBP;
    if (h.hasBudget && h.budgetMultiplierBP < effective) {
      effective = h.budgetMultiplierBP;
    }
    // The clamp is carried, not dropped: a product that hit the largest
    // multiplier this app carries is not the product, and printing it as though
    // it were would be a ceiling smaller than the arithmetic gives.
    final b = multiplyTimes(budgeted, effective);
    final n = byHop[h]!;
    n.ceilingBP = c.value;
    n.ceilingHit = c.clamped;
    n.budgetedBP = b.value;
    n.budgetedHit = b.clamped;
    for (final child in h.children) {
      walk(child, c.value, b.value);
    }
  }

  for (final root in chain.roots) {
    walk(root, oneTimes, oneTimes);
  }

  for (var i = out.length - 1; i >= 0; i--) {
    final n = out[i];
    if (n.hop.children.isEmpty) {
      n.subtreeCeilingBP = n.ceilingBP;
      continue;
    }
    var best = 0;
    for (final c in n.hop.children) {
      final v = byHop[c]!.subtreeCeilingBP;
      if (v > best) best = v;
    }
    n.subtreeCeilingBP = best;
  }
  return out;
}

List<Term> _terms(_Node n) {
  final h = n.hop;
  if (!h.usable) {
    return const <Term>[
      Term(label: 'span', working: 'this hop names no timeout', value: '—'),
    ];
  }
  final terms = <Term>[
    Term(
      label: 'attempts × timeout',
      working: '${h.attempts} × ${formatMillis(h.timeoutMillis)}',
      value: formatMillis(n.attemptsTotal),
    ),
    if (n.delays.isNotEmpty)
      Term(
        label: 'waits between attempts',
        working: n.delays.map(formatMillis).join(' + '),
        value: formatMillis(n.retryDelay),
      )
    else
      Term(
        label: 'waits between attempts',
        working: 'one attempt, so nothing is waited for',
        value: formatMillis(0),
      ),
    Term(
      label: 'span',
      working:
          '${formatMillis(n.attemptsTotal)} + ${formatMillis(n.retryDelay)}',
      value: formatMillis(n.span),
    ),
  ];
  if (h.children.isEmpty) {
    terms.add(
      const Term(
        label: 'what it calls',
        working: 'nothing under this hop',
        value: '0.000s',
      ),
    );
  } else if (!n.demandKnown) {
    terms.add(
      const Term(
        label: 'what it calls',
        working: 'a hop under this one names no timeout',
        value: '—',
      ),
    );
  } else {
    terms.add(
      Term(
        label: 'what it calls',
        working: h.children.map((c) => c.name).join(' + '),
        value: formatMillis(n.demand),
      ),
    );
  }
  if (n.headroomKnown) {
    terms.add(
      Term(
        label: 'headroom in one attempt',
        working: '${formatMillis(h.timeoutMillis)} − ${formatMillis(n.demand)}',
        value: formatMillis(n.headroom),
      ),
    );
  }
  terms.add(
    Term(
      label: 'ceiling to here',
      working: 'attempts of every hop from the entry point, multiplied',
      value: formatTimes(n.ceilingBP),
    ),
  );
  return terms;
}

HopResult _hopResult(_Node n) {
  final h = n.hop;
  return HopResult(
    name: h.name,
    line: h.line,
    depth: h.depth,
    path: h.path,
    attempts: h.attempts,
    timeoutDisplay: h.usable ? formatMillis(h.timeoutMillis) : Labels.unknown,
    spanDisplay: n.spanKnown ? formatMillis(n.span) : Labels.unknown,
    spanKnown: n.spanKnown,
    demandDisplay: n.demandKnown ? formatMillis(n.demand) : Labels.unknown,
    demandKnown: n.demandKnown,
    headroomDisplay: n.headroomKnown
        ? formatMillis(n.headroom)
        : Labels.unknown,
    headroomKnown: n.headroomKnown,
    inverted: n.headroomKnown && n.headroom < 0,
    ceilingDisplay: formatTimes(n.ceilingBP),
    budgetedDisplay: formatTimes(n.budgetedBP),
    hasBudget: h.hasBudget,
    budgetKind: h.budgetKind,
    budgetPercent: h.hasBudget ? h.budgetPercent : 0,
    jitter: h.jitter,
    usable: h.usable,
    terms: _terms(n),
  );
}

String _excerpt(String s, int limit) {
  final text = s.trim();
  if (limit <= 0) return text;
  final runes = text.runes.toList();
  if (runes.length <= limit) return text;
  if (limit <= 1) return '…';
  return '${String.fromCharCodes(runes.take(limit - 1))}…';
}

List<Finding> _issueFindings(
  Chain chain,
  Map<String, Rule> active,
  CheckSettings settings,
  List<_Node> nodes,
) {
  final out = <Finding>[];
  void add(String code, int line, String path, String raw, String detail) {
    final rule = active[code];
    if (rule == null) return;
    out.add(
      Finding(
        findingNo: 0,
        ruleCode: code,
        line: line,
        tier: rule.tier,
        tierLabel: rule.tierLabel,
        hopPath: path,
        excerpt: _excerpt(raw, settings.excerptChars),
        detail: detail,
        ruleTitle: rule.title,
        leavesOpen: rule.leavesOpen,
      ),
    );
  }

  String lineText(int n) =>
      n >= 1 && n <= chain.lines.length ? chain.lines[n - 1].trim() : '';
  String pathOfLine(int n) {
    for (final h in chain.hops) {
      if (h.line == n) return h.path;
    }
    return '';
  }

  for (final issue in chain.issues) {
    add(
      issue.code,
      issue.line,
      pathOfLine(issue.line),
      lineText(issue.line),
      issue.detail,
    );
  }

  final byHop = <Hop, _Node>{for (final n in nodes) n.hop: n};
  for (final n in nodes) {
    final h = n.hop;

    if (h.usable && n.demandKnown && h.children.isNotEmpty) {
      if (n.demand > h.timeoutMillis) {
        add(
          RuleCodes.deadlineInverted,
          h.line,
          h.path,
          h.raw,
          'this hop allows ${formatMillis(h.timeoutMillis)} for one attempt; '
          'the ${h.children.length} hop(s) it calls add up to '
          '${formatMillis(n.demand)}, which is '
          '${formatMillis(n.demand - h.timeoutMillis)} more',
        );
      } else if (n.demand == h.timeoutMillis) {
        add(
          RuleCodes.zeroHeadroom,
          h.line,
          h.path,
          h.raw,
          'this hop allows ${formatMillis(h.timeoutMillis)} for one attempt '
          'and the hops it calls add up to exactly that, so nothing is left '
          "for this hop's own work",
        );
      }
    }
    final parent = h.parent;
    if (parent != null &&
        h.usable &&
        parent.usable &&
        n.span > parent.timeoutMillis) {
      add(
        RuleCodes.childOutlives,
        h.line,
        h.path,
        h.raw,
        'one full run of this hop is up to ${formatMillis(n.span)} '
        '(${h.attempts} attempts of ${formatMillis(h.timeoutMillis)} plus '
        '${formatMillis(n.retryDelay)} of waiting); its caller '
        '"${parent.name}" on line ${parent.line} allows '
        '${formatMillis(parent.timeoutMillis)} per attempt',
      );
    }

    if (h.attempts > 1 &&
        h.capMillis > 0 &&
        h.baseMillis > 0 &&
        h.capMillis < h.baseMillis) {
      add(
        RuleCodes.capBelowBase,
        h.line,
        h.path,
        h.raw,
        'the cap ${formatMillis(h.capMillis)} is below the base '
        '${formatMillis(h.baseMillis)}, so every wait on this hop is '
        '${formatMillis(h.capMillis)} and the factor '
        '${formatHundredths(h.factor)} changes nothing',
      );
    }
    if (h.attempts > 1 &&
        !h.hasBudget &&
        n.subtreeCeilingBP >= settings.fanoutFlagBP) {
      add(
        RuleCodes.noBudget,
        h.line,
        h.path,
        h.raw,
        'this hop makes ${h.attempts} attempts and declares no retry budget; '
        'the path through it reaches ${formatTimes(n.subtreeCeilingBP)} at '
        '"${_deepestLeaf(h, byHop)}" — ${Labels.ceiling}',
      );
    }

    if (h.attempts > 1 && h.jitter == Jitter.none) {
      add(
        RuleCodes.noJitter,
        h.line,
        h.path,
        h.raw,
        '${h.attempts} attempts with jitter=none: every caller that fails at '
        'the same moment waits the same '
        '${formatMillis(n.delays.isEmpty ? 0 : n.delays.first)} and retries '
        'together',
      );
    }
    if (h.attempts > 2 && h.factor <= 100 && h.baseMillis > 0) {
      add(RuleCodes.factorFlat, h.line, h.path, h.raw, _factorFlatDetail(h, n));
    }
    if (h.attempts > 1 &&
        h.capMillis > 0 &&
        !Jitter.upperBoundIsCap(h.jitter)) {
      final uncapped = _uncappedDelays(h);
      final longest = uncapped.isEmpty
          ? 0
          : uncapped.reduce((a, b) => a > b ? a : b);
      if (longest > 0 && longest < h.capMillis) {
        add(
          RuleCodes.capNeverBinds,
          h.line,
          h.path,
          h.raw,
          'the longest wait this hop can reach in ${h.attempts} attempts is '
          '${formatMillis(longest)}, which is below the cap '
          '${formatMillis(h.capMillis)}, so the cap never applies',
        );
      }
    }
  }
  return out;
}

String _deepestLeaf(Hop h, Map<Hop, _Node> byHop) {
  var best = '';
  var bestBP = -1;
  void walk(Hop n) {
    if (n.isLeaf) {
      final r = byHop[n];
      if (r != null && r.ceilingBP > bestBP) {
        bestBP = r.ceilingBP;
        best = n.path;
      }
      return;
    }
    for (final c in n.children) {
      walk(c);
    }
  }

  walk(h);
  return best.isEmpty ? h.path : best;
}
