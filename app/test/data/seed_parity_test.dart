import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/demo_seed.dart';
import 'package:stormcheck_app/data/reference_seed.dart';
import 'package:stormcheck_app/domain/analyse.dart';
import 'package:stormcheck_app/domain/models.dart';

/// The parity gate.
///
/// The browser demonstration carries its own copy of the rule book, the
/// settings, the defaults corpus and the three sample chain files, because it
/// has no Go binary behind it. A copy that has drifted from db/seed/ is a page
/// that says something about a chain file which the product does not say, which
/// is the one thing a demonstration must never do. So this test reads the SQL
/// that ships and holds the Dart to it, field by field.

/// db/seed, relative to app/, which is where `flutter test` runs.
File seedFile(String name) => File('../db/seed/$name');

/// Unwraps a single-quoted SQL string starting at [start], returning the value
/// with doubled quotes collapsed, and the index after the closing quote.
({String value, int next}) readSqlString(String sql, int start) {
  final buf = StringBuffer();
  var i = start + 1;
  while (i < sql.length) {
    if (sql[i] == "'") {
      if (i + 1 < sql.length && sql[i + 1] == "'") {
        buf.write("'");
        i += 2;
        continue;
      }
      return (value: buf.toString(), next: i + 1);
    }
    buf.write(sql[i]);
    i++;
  }
  return (value: buf.toString(), next: i);
}

/// Every single-quoted string in one statement, in order.
List<String> sqlStrings(String statement) {
  final out = <String>[];
  var i = 0;
  while (i < statement.length) {
    if (statement[i] == "'") {
      final read = readSqlString(statement, i);
      out.add(read.value);
      i = read.next;
      continue;
    }
    i++;
  }
  return out;
}

/// Splits a seed file into its statements, respecting quoted strings.
List<String> sqlStatements(String sql) {
  final out = <String>[];
  final buf = StringBuffer();
  var i = 0;
  while (i < sql.length) {
    if (sql[i] == "'") {
      final read = readSqlString(sql, i);
      buf.write("'${read.value.replaceAll("'", "''")}'");
      i = read.next;
      continue;
    }
    if (sql[i] == ';') {
      out.add(buf.toString());
      buf.clear();
      i++;
      continue;
    }
    buf.write(sql[i]);
    i++;
  }
  if (buf.toString().trim().isNotEmpty) {
    out.add(buf.toString());
  }
  return out.where((s) => s.trim().isNotEmpty).toList(growable: false);
}

/// Strips `--` comments that are not inside a string.
String stripComments(String sql) {
  final buf = StringBuffer();
  var i = 0;
  while (i < sql.length) {
    if (sql[i] == "'") {
      final read = readSqlString(sql, i);
      buf.write("'${read.value.replaceAll("'", "''")}'");
      i = read.next;
      continue;
    }
    if (sql[i] == '-' && i + 1 < sql.length && sql[i + 1] == '-') {
      final nl = sql.indexOf('\n', i);
      i = nl < 0 ? sql.length : nl;
      continue;
    }
    buf.write(sql[i]);
    i++;
  }
  return buf.toString();
}

void main() {
  test('db/seed/reference.sql and the Dart rule book carry the same rules', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, Rule>{};

    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO check_rule')) continue;
      // VALUES (1, code, title, tier, rationale, leaves_open, 1, 'seed')
      final strings = sqlStrings(statement);
      expect(strings.length, greaterThanOrEqualTo(5),
          reason: 'cannot read $statement');
      // The tier is the one bare integer on the VALUES line, between the title
      // and the rationale.
      final tier = RegExp(r',\s*(\d+),\s*$').firstMatch(
              statement.split('\n').firstWhere((l) => l.contains('VALUES'))) ??
          RegExp(r',\s*(\d+),').firstMatch(statement);
      expect(tier, isNotNull, reason: 'no tier in $statement');
      fromSql[strings[0]] = Rule(
        code: strings[0],
        title: strings[1],
        tier: int.parse(tier!.group(1)!),
        tierLabel: '',
        tierInScale: true,
        rationale: strings[2],
        leavesOpen: strings[3],
        active: true,
        source: Source.seed,
      );
    }

    expect(fromSql, isNotEmpty,
        reason: 'no INSERT INTO check_rule was read out of reference.sql');
    expect(referenceRules.length, fromSql.length,
        reason: 'the Dart rule book has ${referenceRules.length} rules and '
            'reference.sql has ${fromSql.length}');

    for (final rule in referenceRules) {
      final sqlRule = fromSql[rule.code];
      expect(sqlRule, isNotNull,
          reason: '${rule.code} is in the Dart rule book and not in the SQL');
      expect(rule.title, sqlRule!.title, reason: '${rule.code} title');
      expect(rule.tier, sqlRule.tier, reason: '${rule.code} tier');
      expect(rule.rationale, sqlRule.rationale, reason: '${rule.code} reason');
      expect(rule.leavesOpen, sqlRule.leavesOpen,
          reason: '${rule.code} leaves open');
    }
  });

  test('every shipped rule says what its findings do not settle', () {
    for (final rule in referenceRules) {
      expect(rule.title.trim(), isNotEmpty, reason: rule.code);
      expect(rule.rationale.trim(), isNotEmpty, reason: rule.code);
      expect(rule.leavesOpen.trim(), isNotEmpty, reason: rule.code);
      expect(rule.tier, inInclusiveRange(1, 4),
          reason: '${rule.code} ships outside the four-step scale');
    }
  });

  test('the Dart rule book and the Dart checker know the same codes', () {
    final book = referenceRules.map((r) => r.code).toSet();
    final produced = RuleCodes.all.toSet();
    expect(book.difference(produced), isEmpty,
        reason: 'the rule book carries rules nothing produces');
    expect(produced.difference(book), isEmpty,
        reason: 'the checker produces codes the rule book cannot explain');
  });

  test('db/seed/reference.sql and the Dart settings carry the same values', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, int>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO analysis_setting')) continue;
      final strings = sqlStrings(statement);
      final value = RegExp(r",\s*(\d+),\s*'seed'").firstMatch(statement);
      expect(value, isNotNull, reason: 'no value in $statement');
      fromSql[strings[0]] = int.parse(value!.group(1)!);
    }
    expect(fromSql, isNotEmpty);
    expect(referenceSettings.length, fromSql.length);
    for (final setting in referenceSettings) {
      expect(setting.valueInt, fromSql[setting.key], reason: setting.key);
    }
  });

  test('db/seed/reference.sql and the Dart defaults corpus carry the same rows',
      () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, List<String>>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO client_default')) continue;
      // code, component, setting_name, value_text, doc_quote, doc_url,
      // verified_on, note, 'seed'
      final strings = sqlStrings(statement);
      expect(strings.length, greaterThanOrEqualTo(8),
          reason: 'cannot read $statement');
      fromSql[strings[0]] = strings;
    }
    expect(fromSql, isNotEmpty);
    expect(referenceDefaults.length, fromSql.length);
    for (final row in referenceDefaults) {
      final sqlRow = fromSql[row.code];
      expect(sqlRow, isNotNull, reason: '${row.code} is not in the SQL');
      expect(row.component, sqlRow![1], reason: '${row.code} component');
      expect(row.settingName, sqlRow[2], reason: '${row.code} setting');
      expect(row.value, sqlRow[3], reason: '${row.code} value');
      expect(row.docQuote, sqlRow[4], reason: '${row.code} quote');
      expect(row.docUrl, sqlRow[5], reason: '${row.code} page');
      expect(row.verifiedOn, sqlRow[6], reason: '${row.code} date');
    }
  });

  test('every corpus row can be checked by somebody who wants to', () {
    // A row with no quote, no page or no date is a row that has to be believed,
    // which is the one thing this corpus must never ship.
    expect(referenceDefaults.length, greaterThanOrEqualTo(10));
    for (final row in referenceDefaults) {
      expect(row.docQuote.trim(), isNotEmpty, reason: row.code);
      expect(row.docUrl, startsWith('https://'), reason: row.code);
      expect(RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(row.verifiedOn), isTrue,
          reason: '${row.code} verified on "${row.verifiedOn}"');
    }
  });

  test(
      'the Dart checker produces, for the sample files, the findings '
      'db/seed/demo.sql stored', () {
    final sql = stripComments(seedFile('demo.sql').readAsStringSync());

    final stored = <String, List<String>>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO chain_finding')) continue;
      final head = RegExp(r"SELECT 1, r\.id, (\d+), '([^']+)', (\d+), (\d+),")
          .firstMatch(statement);
      final ref = RegExp(r"r\.reference = '([^']+)'").firstMatch(statement);
      expect(head, isNotNull, reason: 'cannot read the finding in $statement');
      expect(ref, isNotNull, reason: 'cannot read the reading in $statement');
      stored
          .putIfAbsent(ref!.group(1)!, () => <String>[])
          .add('${head!.group(3)} ${head.group(2)}');
    }

    final settings = CheckSettings.from(referenceSettings);
    var sawFindings = false;
    var sawClean = false;

    for (final sample in demoSamples) {
      final report =
          analyse(sample.source, sample.filename, referenceRules, settings);
      final got = <String>[
        for (final f in report.findings) '${f.line} ${f.ruleCode}',
      ];
      expect(got, stored[sample.reference] ?? <String>[],
          reason: '${sample.reference} (${sample.filename})');
      if (got.isEmpty) {
        sawClean = true;
      } else {
        sawFindings = true;
      }
    }

    // Both halves have to have been exercised, or an empty stored list and an
    // empty produced list would agree for no reason.
    expect(sawFindings, isTrue);
    expect(sawClean, isTrue);
  });

  test('db/seed/demo.sql and the Dart samples store the same figures', () {
    final sql = stripComments(seedFile('demo.sql').readAsStringSync());
    final settings = CheckSettings.from(referenceSettings);

    var checked = 0;
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO chain_run')) continue;
      final strings = sqlStrings(statement);
      final reference = strings[0];
      final sample =
          demoSamples.where((s) => s.reference == reference).toList();
      expect(sample, hasLength(1), reason: '$reference is not a Dart sample');
      final report =
          analyse(sample.first.source, sample.first.filename, referenceRules, settings);

      // line_count, hop_count, finding_count, worst_span_millis,
      // worst_span_known, leaf_ceiling_bp on the figures line.
      final figures = RegExp(r'\n\s*(\d+), (\d+), (\d+), (\d+), (\d+),\s*\n\s*(\d+),')
          .firstMatch(statement);
      expect(figures, isNotNull, reason: 'cannot read the figures for $reference');
      expect(int.parse(figures!.group(2)!), report.hopCount,
          reason: '$reference hop count');
      expect(int.parse(figures.group(3)!), report.findings.length,
          reason: '$reference finding count');
      expect(formatMillis(int.parse(figures.group(4)!)),
          report.worstSpanDisplay,
          reason: '$reference span');
      expect(formatTimes(int.parse(figures.group(6)!)),
          report.leafCeilingDisplay,
          reason: '$reference ceiling');
      checked++;
    }
    expect(checked, demoSamples.length);
  });

  test('every sample carries the marker that says it is made up', () {
    expect(demoSamples, isNotEmpty);
    for (final sample in demoSamples) {
      expect(sample.reference, startsWith(Run.sampleReferencePrefix),
          reason: sample.reference);
    }
  });

  test('the sample marker is the same string on both sides', () {
    // scripts/verify.sh checks this against backend/domain as well. Here it is
    // checked against what the sample data actually uses, because a marker that
    // matches the Go constant but not the rows is still a marker that means
    // nothing.
    final sql = seedFile('demo.sql').readAsStringSync();
    expect(sql, contains("'${Run.sampleReferencePrefix}0001'"));
  });

  test('the words a figure is shown under are the same string on both sides',
      () {
    // The Go side sends its own copy with every report; these are what the
    // browser demonstration uses when it has no service to ask. A demonstration
    // that described a figure differently from the product would be a claim
    // about the product that nothing backs.
    final go = File('../backend/domain/analyse.go').readAsStringSync();
    expect(go, contains('SpanLabel     = "${Labels.span}"'));
    expect(go, contains('CeilingLabel  = "${Labels.ceiling}"'));
    expect(go, contains('BudgetedLabel = "${Labels.budgeted}"'));
    expect(go, contains('NoBudgetNote  = "${Labels.noBudget}"'));

    final defaults = File('../backend/domain/clientdefault.go').readAsStringSync();
    expect(defaults, contains('DefaultsNotice = "${Labels.defaultsNotice}"'));
  });
}
