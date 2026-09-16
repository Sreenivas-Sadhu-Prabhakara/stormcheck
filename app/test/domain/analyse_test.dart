import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/reference_seed.dart';
import 'package:stormcheck_app/domain/analyse.dart';
import 'package:stormcheck_app/domain/models.dart';

/// The parity fixtures.
///
/// Every case in this file is a case backend/domain/analyse_test.go works out by
/// hand, with the same input and the same expected figure. The Dart port exists
/// only because the browser demonstration has no Go service to ask, and a port
/// that has drifted is a page that says something about a chain file which the
/// product does not say — so the drift is what these tests are for.

const String workedExample =
    'gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full\n'
    '  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%\n'
    '    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none\n'
    '    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full\n';

Report read(String source, {String filename = 'checkout.chain'}) => analyse(
  source,
  filename,
  referenceRules,
  CheckSettings.from(referenceSettings),
);

HopResult hop(Report report, String name) =>
    report.hops.firstWhere((h) => h.name == name);

List<String> hits(Report report) =>
    report.findings.map((f) => '${f.line} ${f.ruleCode}').toList();

void main() {
  group('the worked example', () {
    test('every hop\'s span is the sum the Go side computes', () {
      final report = read(workedExample);
      // 3 × 30.000s = 90.000s, waits 0.500s + 1.000s, span 91.500s
      expect(hop(report, 'gateway').spanDisplay, '91.500s');
      // 3 × 8.000s = 24.000s, waits 0.100s + 0.200s, span 24.300s
      expect(hop(report, 'checkout').spanDisplay, '24.300s');
      // 3 × 5.000s = 15.000s, waits 0.200s + 0.400s, span 15.600s
      expect(hop(report, 'payments').spanDisplay, '15.600s');
      // 2 × 2.000s = 4.000s, one wait of 0.050s, span 4.050s
      expect(hop(report, 'ledger').spanDisplay, '4.050s');
    });

    test('demand and headroom are the sums the Go side computes', () {
      final report = read(workedExample);
      expect(hop(report, 'checkout').demandDisplay, '19.650s');
      expect(hop(report, 'checkout').headroomDisplay, '-11.650s');
      expect(hop(report, 'checkout').inverted, isTrue);
      expect(hop(report, 'gateway').demandDisplay, '24.300s');
      expect(hop(report, 'gateway').headroomDisplay, '5.700s');
      expect(hop(report, 'gateway').inverted, isFalse);
      // A leaf calls nothing: its demand is zero and known, not unknown.
      expect(hop(report, 'payments').demandKnown, isTrue);
      expect(hop(report, 'payments').demandDisplay, '0.000s');
    });

    test('the headline figures are the ones the Go side computes', () {
      final report = read(workedExample);
      expect(report.worstSpanDisplay, '91.500s');
      expect(report.leafCeilingDisplay, '27.00×');
      expect(report.leafCeilingPath, 'gateway > checkout > payments');
      expect(report.budgetDeclared, isTrue);
      // 3 × 1.20 × 3 = 10.80
      expect(report.budgetedDisplay, '10.80×');
      expect(report.budgetedPath, 'gateway > checkout > payments');
    });

    test(
      'the findings are the ones the Go side produces, in the same order',
      () {
        final report = read(workedExample);
        expect(hits(report), <String>[
          '1 SC-CAP-NEVER-BINDS',
          '1 SC-RETRY-NO-BUDGET',
          '2 SC-CAP-NEVER-BINDS',
          '2 SC-DEADLINE-INVERTED',
          '3 SC-CAP-NEVER-BINDS',
          '3 SC-CHILD-OUTLIVES-CALLER',
          '3 SC-NO-JITTER',
          '3 SC-RETRY-NO-BUDGET',
          '4 SC-CAP-NEVER-BINDS',
          '4 SC-RETRY-NO-BUDGET',
        ]);
        final inverted = report.findings.firstWhere(
          (f) => f.ruleCode == RuleCodes.deadlineInverted,
        );
        expect(inverted.detail, contains('8.000s'));
        expect(inverted.detail, contains('19.650s'));
        expect(inverted.detail, contains('11.650s'));
        expect(inverted.hopPath, 'gateway > checkout');
      },
    );

    test('every finding carries what it does not settle', () {
      final report = read(workedExample);
      expect(report.findings, isNotEmpty);
      for (final f in report.findings) {
        expect(f.leavesOpen.trim(), isNotEmpty, reason: f.ruleCode);
        expect(f.ruleTitle.trim(), isNotEmpty, reason: f.ruleCode);
      }
    });
  });

  test('a clean file produces nothing at all', () {
    final report = read(
      'edge      timeout=20s attempts=2 base=200ms factor=2 jitter=full  budget=envoy:10%\n'
      '  catalog timeout=6s  attempts=2 base=100ms factor=2 jitter=equal budget=grpc:10%\n',
      filename: 'clean.chain',
    );
    expect(hits(report), isEmpty);
    expect(report.worstSpanDisplay, '40.200s');
    expect(report.leafCeilingDisplay, '4.00×');
    // 1.10 × 1.10 = 1.21
    expect(report.budgetedDisplay, '1.21×');
  });

  test('one fixture per rule, the same ones the Go side uses', () {
    final fixtures = <String, String>{
      RuleCodes.noFields: 'payments\n',
      RuleCodes.bareField: 'payments timeout=5s retries\n',
      RuleCodes.unknownKey: 'payments timeout=5s retries=3\n',
      RuleCodes.duplicateKey: 'payments timeout=5s timeout=9s\n',
      RuleCodes.badDuration: 'payments timeout=5\n',
      RuleCodes.badNumber: 'payments timeout=5s attempts=many\n',
      RuleCodes.indent: '  payments timeout=5s\n',
      RuleCodes.noTimeout: 'payments attempts=3\n',
      RuleCodes.deadlineInverted: 'a timeout=1s\n  b timeout=2s\n',
      RuleCodes.childOutlives: 'a timeout=1s\n  b timeout=2s\n',
      RuleCodes.zeroHeadroom: 'a timeout=2s\n  b timeout=2s\n',
      RuleCodes.capBelowBase: 'a timeout=30s attempts=2 base=1s cap=500ms\n',
      RuleCodes.noBudget:
          'a timeout=30s attempts=3\n  b timeout=1s attempts=3\n',
      RuleCodes.noJitter: 'a timeout=30s attempts=2 base=1s jitter=none\n',
      RuleCodes.factorFlat: 'a timeout=30s attempts=3 base=1s factor=1\n',
      RuleCodes.capNeverBinds: 'a timeout=30s attempts=2 base=100ms cap=10s\n',
    };
    for (final code in RuleCodes.all) {
      final source = fixtures[code];
      expect(source, isNotNull, reason: '$code has no fixture');
      final report = read(source!, filename: 'fixture.chain');
      expect(
        report.findings.map((f) => f.ruleCode),
        contains(code),
        reason: 'produced ${hits(report)}',
      );
    }
  });

  // Parity with TestAnalyse_AFactorBelowOneShrinksTheWaitsAndTheFindingSaysSo.
  //
  // A factor BELOW one shrinks the waits rather than holding them at the base,
  // so the detail must name the waits the working prints, not the base delay.
  test('a factor below one shrinks the waits and the finding says so', () {
    final cases = <Map<String, Object>>[
      <String, Object>{
        'line': 'a timeout=60s attempts=4 base=4s factor=0.5 jitter=full\n',
        'working': '4.000s + 2.000s + 1.000s',
        'want': <String>['factor is 0.5', '4.000s, 2.000s, 1.000s', 'shrinks'],
        'absent': <String>['all 3 waits are 4.000s', 'never grows'],
      },
      <String, Object>{
        'line': 'b timeout=60s attempts=3 base=4s factor=0 jitter=full\n',
        'working': '4.000s + 0.000s',
        'want': <String>['factor is 0', '4.000s, 0.000s', 'shrinks'],
        'absent': <String>['all 2 waits are 4.000s'],
      },
      <String, Object>{
        'line': 'c timeout=60s attempts=4 base=4s factor=1 jitter=full\n',
        'working': '4.000s + 4.000s + 4.000s',
        'want': <String>[
          'factor is 1',
          'all 3 waits are 4.000s',
          'never grows',
        ],
        'absent': <String>['shrinks'],
      },
      <String, Object>{
        'line':
            'd timeout=60s attempts=4 base=4s factor=0.5 cap=1s jitter=full\n',
        'working': '1.000s + 1.000s + 1.000s',
        'want': <String>['all 3 waits are 1.000s'],
        'absent': <String>['4.000s'],
      },
    ];
    for (final c in cases) {
      final String line = c['line']! as String;
      final report = read(line, filename: 'flat.chain');
      final h = hop(report, line.substring(0, 1));
      // The working under the findings prints the waits; the detail must agree
      // with it, so the expected waits are checked against that term first.
      final waits = h.terms.firstWhere(
        (t) => t.label == 'waits between attempts',
      );
      expect(waits.working, c['working'], reason: line);
      final f = report.findings.firstWhere(
        (f) => f.ruleCode == RuleCodes.factorFlat,
      );
      for (final w in c['want']! as List<String>) {
        expect(f.detail, contains(w), reason: line);
      }
      for (final a in c['absent']! as List<String>) {
        expect(f.detail, isNot(contains(a)), reason: line);
      }
    }
  });

  test('a retired rule reports nothing', () {
    final full = read(workedExample);
    expect(
      full.findings.map((f) => f.ruleCode),
      contains(RuleCodes.deadlineInverted),
    );

    final reduced = analyse(workedExample, 'checkout.chain', <Rule>[
      for (final r in referenceRules)
        r.code == RuleCodes.deadlineInverted ? r.copyWith(active: false) : r,
    ], CheckSettings.from(referenceSettings));
    expect(
      reduced.findings.map((f) => f.ruleCode),
      isNot(contains(RuleCodes.deadlineInverted)),
    );
    expect(
      reduced.findings.map((f) => f.ruleCode),
      contains(RuleCodes.childOutlives),
      reason: 'retiring one rule silenced another',
    );
  });

  group('degenerate inputs render a neutral state', () {
    test('an empty file', () {
      final report = read('', filename: 'empty.chain');
      expect(report.empty, isTrue);
      expect(report.findings, isEmpty);
      expect(report.worstSpanKnown, isFalse);
      expect(report.worstSpanDisplay, Labels.unknown);
      expect(report.note, contains('nothing to add up'));
    });

    test('one hop and nothing under it', () {
      final report = read('only timeout=5s\n', filename: 'one.chain');
      expect(report.singleHop, isTrue);
      expect(
        report.findings.map((f) => f.ruleCode),
        isNot(contains(RuleCodes.deadlineInverted)),
      );
      expect(report.note, contains('no caller deadline'));
    });

    test('a hop with no timeout leaves its caller\'s demand unknown', () {
      final report = read(
        'a timeout=1s\n  b attempts=3\n',
        filename: 'unknown.chain',
      );
      final a = hop(report, 'a');
      expect(a.demandKnown, isFalse);
      expect(a.demandDisplay, Labels.unknown);
      expect(a.headroomKnown, isFalse);
      expect(
        report.findings.map((f) => f.ruleCode),
        isNot(contains(RuleCodes.deadlineInverted)),
      );
      expect(
        report.findings.map((f) => f.ruleCode),
        contains(RuleCodes.noTimeout),
      );
    });
  });

  test('with no budget anywhere the second figure is an em-dash', () {
    final report = read(
      'a timeout=30s attempts=3\n  b timeout=1s attempts=3\n',
      filename: 'nobudget.chain',
    );
    expect(report.budgetDeclared, isFalse);
    expect(report.budgetedDisplay, Labels.unknown);
    expect(report.noBudgetNote, Labels.noBudget);
  });

  test('a budget never raises the ceiling', () {
    final report = read(
      'a timeout=30s attempts=2 budget=envoy:500%\n',
      filename: 'w.chain',
    );
    expect(report.leafCeilingDisplay, '2.00×');
    expect(report.budgetedDisplay, '2.00×');
  });

  group('the backoff, under every jitter mode', () {
    const cases = <String, List<String>>{
      '': <String>['0.100s', '0.200s', '0.400s'],
      ' jitter=none': <String>['0.100s', '0.200s', '0.400s'],
      ' jitter=full': <String>['0.100s', '0.200s', '0.400s'],
      ' jitter=equal': <String>['0.100s', '0.200s', '0.400s'],
      // Decorrelated is drawn from a range held down only by the cap, so from
      // the first retry its longest possible wait IS the cap.
      ' jitter=decorrelated': <String>['1.000s', '1.000s', '1.000s'],
    };
    cases.forEach((suffix, expected) {
      test('jitter${suffix.isEmpty ? " unstated" : suffix}', () {
        final report = read(
          'a timeout=30s attempts=4 base=100ms factor=2 cap=1s$suffix\n',
          filename: 'jitter.chain',
        );
        final working = hop(
          report,
          'a',
        ).terms.firstWhere((t) => t.label == 'waits between attempts').working;
        expect(working, expected.join(' + '));
      });
    });
  });

  test('a fractional factor rounds up at every step', () {
    // 100ms, then 150, then 225, then 337.5 rounded up to 338.
    final report = read(
      'a timeout=60s attempts=5 base=100ms factor=1.5 jitter=full\n',
      filename: 'frac.chain',
    );
    final working = hop(
      report,
      'a',
    ).terms.firstWhere((t) => t.label == 'waits between attempts').working;
    expect(working, '0.100s + 0.150s + 0.225s + 0.338s');
  });

  test('the cap holds every wait down', () {
    final report = read(
      'a timeout=60s attempts=6 base=1s factor=10 cap=4s jitter=full\n',
      filename: 'cap.chain',
    );
    final working = hop(
      report,
      'a',
    ).terms.firstWhere((t) => t.label == 'waits between attempts');
    expect(working.working, '1.000s + 4.000s + 4.000s + 4.000s + 4.000s');
    expect(working.value, '17.000s');
  });

  group('the units are the same on both sides', () {
    test('a duration is exact to the millisecond', () {
      expect(formatMillis(0), '0.000s');
      expect(formatMillis(1), '0.001s');
      expect(formatMillis(19700), '19.700s');
      expect(formatMillis(-11650), '-11.650s');
    });

    test('a multiplier is exact to the basis point', () {
      expect(formatTimes(oneTimes), '1.00×');
      expect(formatTimes(270000), '27.00×');
      expect(formatTimes(12000), '1.20×');
    });

    test('a ceiling is rounded up, never down', () {
      // 1.005 × 1.005 = 1.010025, which is rounded up to 1.01 rather than down.
      expect(multiplyTimes(10050, 10050).value, 10101);
      expect(multiplyTimes(3 * oneTimes, 3 * oneTimes).value, 9 * oneTimes);
    });

    test('a duration with no unit is refused, not guessed at', () {
      expect(parseMillis('30'), isNull);
      expect(parseMillis('250ms'), 250);
      expect(parseMillis('30s'), 30000);
      expect(parseMillis('2m'), 120000);
      expect(parseMillis('1h'), 3600000);
      expect(parseMillis('1.5s'), isNull);
      expect(parseMillis('25h'), isNull);
    });
  });

  test('the working shows every term', () {
    final report = read(workedExample);
    final checkout = hop(report, 'checkout');
    final working = <String, String>{
      for (final t in checkout.terms) t.label: t.working,
    };
    expect(working['attempts × timeout'], '3 × 8.000s');
    expect(working['waits between attempts'], '0.100s + 0.200s');
    expect(working['span'], '24.000s + 0.300s');
    expect(working['what it calls'], 'payments + ledger');
    expect(working['headroom in one attempt'], '8.000s − 19.650s');
  });

  test('the same file read twice gives the same report', () {
    expect(hits(read(workedExample)), hits(read(workedExample)));
  });
}
