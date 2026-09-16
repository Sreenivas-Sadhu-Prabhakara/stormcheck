import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/api_client.dart';
import 'package:stormcheck_app/data/demo_api_client.dart';
import 'package:stormcheck_app/data/demo_seed.dart';
import 'package:stormcheck_app/data/reference_seed.dart';
import 'package:stormcheck_app/domain/analyse.dart';
import 'package:stormcheck_app/domain/models.dart';

/// The browser demonstration's service, checked against the same rules the Go
/// service is checked against. A demonstration that behaved differently from
/// the product would be a claim about the product that nothing backs.
void main() {
  test('it ships the rule book, the settings and the corpus', () async {
    final client = DemoApiClient();
    expect((await client.listRules()).length, referenceRules.length);
    expect((await client.listSettings()).length, referenceSettings.length);
    expect((await client.listDefaults()).length, referenceDefaults.length);
    expect((await client.listRuns()).length, demoSamples.length);
  });

  test('every shipped row starts as a shipped default', () async {
    final client = DemoApiClient();
    for (final r in await client.listRules()) {
      expect(r.source, Source.seed, reason: r.code);
    }
    for (final s in await client.listSettings()) {
      expect(s.source, Source.seed, reason: s.key);
    }
    for (final d in await client.listDefaults()) {
      expect(d.source, Source.seed, reason: d.code);
    }
  });

  test('a write flips provenance, permanently', () async {
    final client = DemoApiClient();
    final rule =
        await client.setRuleActive(RuleCodes.noJitter, active: false);
    expect(rule.source, Source.user);
    expect(rule.active, isFalse);

    // And a retired rule is out of the rule book the checker reads.
    final report = await client.analyse(
        filename: 'x.chain',
        source: 'a timeout=30s attempts=2 base=1s jitter=none\n');
    expect(report.findings.map((f) => f.ruleCode),
        isNot(contains(RuleCodes.noJitter)));
  });

  test('a saved reading cannot take the sample marker', () async {
    final client = DemoApiClient();
    await expectLater(
      client.createRun(RunDraft(
        reference: '${Run.sampleReferencePrefix}MINE',
        title: 't',
        filename: 'f.chain',
        runDate: '2026-02-01',
        source: 'a timeout=1s\n',
      )),
      throwsA(isA<ApiException>()),
    );
  });

  test('a reading can be kept and read back with its file', () async {
    final client = DemoApiClient();
    const source = 'gateway timeout=30s attempts=3\n  api timeout=1s attempts=3\n';
    final run = await client.createRun(const RunDraft(
      reference: 'CHAIN-1',
      title: 'A kept reading',
      filename: 'saved.chain',
      runDate: '2026-02-01',
      source: source,
    ));
    expect(run.isSample, isFalse);
    final read = await client.getRun(run.id);
    expect(read.sourceText, source);
    expect(read.findings.length, run.findingCount);
  });

  test('the same reference twice is refused', () async {
    final client = DemoApiClient();
    const draft = RunDraft(
      reference: 'CHAIN-1',
      title: 't',
      filename: 'f.chain',
      runDate: '2026-02-01',
      source: 'a timeout=1s\n',
    );
    await client.createRun(draft);
    await expectLater(client.createRun(draft), throwsA(isA<ApiException>()));
  });

  test('a date that does not exist is refused, not accepted for its shape',
      () async {
    final client = DemoApiClient();
    await expectLater(
      client.createRun(const RunDraft(
        reference: 'CHAIN-2',
        title: 't',
        filename: 'f.chain',
        runDate: '2026-02-30',
        source: 'a timeout=1s\n',
      )),
      throwsA(isA<ApiException>()),
    );
  });

  test('a corpus row with no quote or no page is refused', () async {
    final client = DemoApiClient();
    const good = ClientDefaultUpdate(
      component: 'nginx',
      settingName: 'proxy_connect_timeout',
      value: '75s',
      docQuote: 'proxy_connect_timeout 75s;',
      docUrl: 'https://nginx.org/en/docs/http/ngx_http_proxy_module.html',
      verifiedOn: '2026-09-16',
      note: '',
    );
    final ok =
        await client.updateDefault('nginx.proxy_connect_timeout', good);
    expect(ok.value, '75s');
    expect(ok.source, Source.user);

    for (final bad in <ClientDefaultUpdate>[
      ClientDefaultUpdate(
        component: good.component,
        settingName: good.settingName,
        value: good.value,
        docQuote: '',
        docUrl: good.docUrl,
        verifiedOn: good.verifiedOn,
        note: '',
      ),
      ClientDefaultUpdate(
        component: good.component,
        settingName: good.settingName,
        value: good.value,
        docQuote: good.docQuote,
        docUrl: 'the manual',
        verifiedOn: good.verifiedOn,
        note: '',
      ),
      ClientDefaultUpdate(
        component: good.component,
        settingName: good.settingName,
        value: good.value,
        docQuote: good.docQuote,
        docUrl: good.docUrl,
        verifiedOn: '2026-13-01',
        note: '',
      ),
    ]) {
      await expectLater(
        client.updateDefault('nginx.proxy_connect_timeout', bad),
        throwsA(isA<ApiException>()),
      );
    }
  });

  // The corpus is a table the arithmetic never reads. Rewriting every row of it
  // must not move a single figure in a report.
  test('rewriting the whole corpus moves no figure', () async {
    final client = DemoApiClient();
    const source = 'gateway timeout=30s attempts=3\n  api timeout=1s attempts=3\n';
    final before = await client.analyse(filename: 'x.chain', source: source);

    for (final row in await client.listDefaults()) {
      await client.updateDefault(
        row.code,
        const ClientDefaultUpdate(
          component: 'nonsense',
          settingName: 'nonsense',
          value: '999999h',
          docQuote: 'nonsense',
          docUrl: 'https://example.invalid/nonsense',
          verifiedOn: '1999-01-01',
          note: 'nonsense',
        ),
      );
    }

    final after = await client.analyse(filename: 'x.chain', source: source);
    expect(after.worstSpanDisplay, before.worstSpanDisplay);
    expect(after.leafCeilingDisplay, before.leafCeilingDisplay);
    expect(after.budgetedDisplay, before.budgetedDisplay);
    expect(after.findings.length, before.findings.length);
  });

  test('a rule edit that leaves nothing open is refused', () async {
    final client = DemoApiClient();
    await expectLater(
      client.updateRule(
          RuleCodes.noJitter,
          const RuleUpdate(
              title: 'x', tier: 1, rationale: 'y', leavesOpen: '')),
      throwsA(isA<ApiException>()),
    );
  });
}
