import '../domain/analyse.dart' as engine;
import '../domain/models.dart';
import 'api_client.dart';
import 'demo_seed.dart';
import 'reference_seed.dart';

/// The browser demonstration's service, in memory.
///
/// It holds the same rows db/seed/reference.sql and db/seed/demo.sql write, and
/// it reads a chain file with the Dart port of the same arithmetic the Go
/// service uses. Nothing here reaches a network, and nothing is stored anywhere
/// but this tab: reload the page and it is as it was.
///
/// The screens cannot tell this apart from [HttpApiClient]. That is the point —
/// a demonstration that behaved differently from the product would be a claim
/// about the product that nothing backs.
class DemoApiClient implements ApiClient {
  DemoApiClient() {
    for (final r in referenceRules) {
      _rules[r.code] = r;
    }
    for (final s in referenceSettings) {
      _settings[s.key] = s;
    }
    for (final d in referenceDefaults) {
      _defaults[d.code] = d;
    }
    for (final sample in demoSamples) {
      final report = _read(sample.source, sample.filename);
      _nextId++;
      _runs[_nextId] = Run(
        id: _nextId,
        reference: sample.reference,
        title: sample.title,
        filename: sample.filename,
        runDate: sample.runDate,
        sourceText: sample.source,
        lineCount: report.lineCount,
        hopCount: report.hopCount,
        findingCount: report.findings.length,
        worstSpanDisplay: report.worstSpanDisplay,
        spanLabel: report.spanLabel,
        leafCeilingDisplay: report.leafCeilingDisplay,
        leafCeilingPath: report.leafCeilingPath,
        ceilingLabel: report.ceilingLabel,
        budgetedDisplay: report.budgetedDisplay,
        budgetedLabel: report.budgetedLabel,
        budgetDeclared: report.budgetDeclared,
        noBudgetNote: report.noBudgetNote,
        findings: report.findings,
      );
    }
  }

  final Map<String, Rule> _rules = <String, Rule>{};
  final Map<String, Setting> _settings = <String, Setting>{};
  final Map<String, ClientDefault> _defaults = <String, ClientDefault>{};
  final Map<int, Run> _runs = <int, Run>{};
  int _nextId = 0;

  Report _read(String source, String filename) => engine.analyse(
        source,
        filename,
        _rules.values.toList(),
        engine.CheckSettings.from(_settings.values.toList()),
      );

  @override
  Future<List<Rule>> listRules({bool includeRetired = false}) async {
    final out = _rules.values
        .where((r) => includeRetired || r.active)
        .toList()
      ..sort((a, b) => a.code.compareTo(b.code));
    return out;
  }

  @override
  Future<Rule> updateRule(String code, RuleUpdate update) async {
    final existing = _rules[code];
    if (existing == null) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    final errors = <String, String>{};
    if (update.title.trim().isEmpty || update.title.length > 200) {
      errors['title'] = 'title must be between 1 and 200 characters';
    }
    if (update.tier < 1 || update.tier > 4) {
      errors['tier'] = 'tier must be 1, 2, 3 or 4';
    }
    if (update.rationale.trim().isEmpty) {
      errors['rationale'] = 'the reason must be between 1 and 600 characters';
    }
    if (update.leavesOpen.trim().isEmpty) {
      errors['leavesOpen'] =
          'what the finding leaves open must be between 1 and 600 characters; '
          'a finding with nothing written here claims to settle more than it does';
    }
    if (errors.isNotEmpty) {
      throw ApiException(400, errors);
    }
    final updated = existing.copyWith(
      title: update.title,
      tier: update.tier,
      tierLabel: _tierLabel(update.tier),
      tierInScale: update.tier >= 1 && update.tier <= 4,
      rationale: update.rationale,
      leavesOpen: update.leavesOpen,
      source: Source.user,
    );
    _rules[code] = updated;
    return updated;
  }

  @override
  Future<Rule> setRuleActive(String code, {required bool active}) async {
    final existing = _rules[code];
    if (existing == null) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    final updated = existing.copyWith(active: active, source: Source.user);
    _rules[code] = updated;
    return updated;
  }

  @override
  Future<List<Setting>> listSettings() async {
    final out = _settings.values.toList()
      ..sort((a, b) => a.key.compareTo(b.key));
    return out;
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final existing = _settings[key];
    if (existing == null) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    if (valueInt < 1) {
      throw ApiException(
          400, <String, String>{'valueInt': 'this setting must be at least 1'});
    }
    if (key == SettingKeys.fanoutFlagBP && valueInt < engine.oneTimes) {
      throw ApiException(400, <String, String>{
        'valueInt': 'a fan-out threshold below 1.00× would report every hop; '
            '10000 is 1.00× and 80000 is 8.00×',
      });
    }
    final updated = existing.copyWith(valueInt: valueInt, source: Source.user);
    _settings[key] = updated;
    return updated;
  }

  @override
  Future<List<ClientDefault>> listDefaults() async {
    final out = _defaults.values.toList()
      ..sort((a, b) => a.code.compareTo(b.code));
    return out;
  }

  @override
  Future<ClientDefault> updateDefault(
      String code, ClientDefaultUpdate update) async {
    final existing = _defaults[code];
    if (existing == null) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    final errors = <String, String>{};
    if (update.component.trim().isEmpty) {
      errors['component'] = "the software's name is required";
    }
    if (update.value.trim().isEmpty) {
      errors['value'] = 'the value is required';
    }
    if (update.docQuote.trim().isEmpty) {
      errors['docQuote'] =
          'quote the sentence the value comes from; a row with no quote is a '
          'row nobody can check';
    }
    if (!update.docUrl.startsWith('http://') &&
        !update.docUrl.startsWith('https://')) {
      errors['docUrl'] =
          'the page must be a http:// or https:// address, so it can be opened '
          'and checked';
    }
    if (!_looksLikeADate(update.verifiedOn)) {
      errors['verifiedOn'] = 'the day the page was last opened, as YYYY-MM-DD';
    }
    if (errors.isNotEmpty) {
      throw ApiException(400, errors);
    }
    final updated = existing.copyWith(
      component: update.component,
      settingName: update.settingName,
      value: update.value,
      docQuote: update.docQuote,
      docUrl: update.docUrl,
      verifiedOn: update.verifiedOn,
      note: update.note,
      source: Source.user,
    );
    _defaults[code] = updated;
    return updated;
  }

  @override
  Future<Report> analyse(
      {required String filename, required String source}) async {
    if (source.isEmpty) {
      throw ApiException(
          400, <String, String>{'source': 'the chain file to read is required'});
    }
    return _read(source, filename.isEmpty ? 'chain' : filename);
  }

  @override
  Future<List<Run>> listRuns({int limit = 0}) async {
    final out = _runs.values.toList()..sort((a, b) => b.id.compareTo(a.id));
    if (limit > 0 && out.length > limit) {
      return out.sublist(0, limit);
    }
    return out;
  }

  @override
  Future<Run> getRun(int id) async {
    final run = _runs[id];
    if (run == null) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    return run;
  }

  @override
  Future<Run> createRun(RunDraft draft) async {
    final errors = <String, String>{};
    if (draft.reference.trim().isEmpty) {
      errors['reference'] = 'reference must be between 1 and 40 characters';
    } else if (draft.reference
        .toUpperCase()
        .startsWith(Run.sampleReferencePrefix)) {
      errors['reference'] =
          'reference cannot start with ${Run.sampleReferencePrefix}, which '
          'marks the sample data this app ships with';
    } else if (_runs.values.any((r) =>
        r.reference.toUpperCase() == draft.reference.toUpperCase())) {
      errors['reference'] = 'a saved run with this reference already exists';
    }
    if (draft.title.trim().isEmpty) {
      errors['title'] = 'title must be between 1 and 120 characters';
    }
    if (draft.source.isEmpty) {
      errors['source'] = 'the chain file itself is required, so the run can be '
          're-derived from it';
    }
    if (!_looksLikeADate(draft.runDate)) {
      errors['runDate'] = 'the date the chain was read, as YYYY-MM-DD';
    }
    if (errors.isNotEmpty) {
      throw ApiException(400, errors);
    }
    final report = _read(draft.source,
        draft.filename.isEmpty ? 'chain' : draft.filename);
    _nextId++;
    final run = Run(
      id: _nextId,
      reference: draft.reference,
      title: draft.title,
      filename: draft.filename,
      runDate: draft.runDate,
      sourceText: draft.source,
      lineCount: report.lineCount,
      hopCount: report.hopCount,
      findingCount: report.findings.length,
      worstSpanDisplay: report.worstSpanDisplay,
      spanLabel: report.spanLabel,
      leafCeilingDisplay: report.leafCeilingDisplay,
      leafCeilingPath: report.leafCeilingPath,
      ceilingLabel: report.ceilingLabel,
      budgetedDisplay: report.budgetedDisplay,
      budgetedLabel: report.budgetedLabel,
      budgetDeclared: report.budgetDeclared,
      noBudgetNote: report.noBudgetNote,
      findings: report.findings,
    );
    _runs[_nextId] = run;
    return run;
  }
}

String _tierLabel(int tier) {
  switch (tier) {
    case 1:
      return 'deadline';
    case 2:
      return 'setting';
    case 3:
      return 'habit';
    case 4:
      return 'syntax';
    default:
      return 'outside the four-step scale';
  }
}

/// A strict YYYY-MM-DD check, including the month and the day, so a date only
/// the Go side would reject is not accepted here.
bool _looksLikeADate(String s) {
  if (!RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(s)) return false;
  final year = int.parse(s.substring(0, 4));
  final month = int.parse(s.substring(5, 7));
  final day = int.parse(s.substring(8, 10));
  if (year < 1900 || year > 2999) return false;
  if (month < 1 || month > 12) return false;
  final leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
  const lengths = <int>[31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  final maxDay = month == 2 && leap ? 29 : lengths[month - 1];
  return day >= 1 && day <= maxDay;
}
