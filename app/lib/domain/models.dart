/// The shapes the screens work with, and the words that must never differ
/// between this app and the Go service behind it.
///
/// Everything here is a plain data class built from the service's JSON. The one
/// piece of real arithmetic on this side lives in analyse.dart, and it exists
/// only because the browser demonstration has no service to ask; it is parity
/// tested against the Go fixtures.
library;

/// Where a row's current values came from.
enum Source {
  /// Still the values this app shipped with. The reference seed may update it.
  seed,

  /// Somebody has written to it. The reference seed never touches it again.
  user;

  static Source parse(String? raw) =>
      raw == 'seed' ? Source.seed : Source.user;

  /// Whether the row still carries shipped values. Every screen that shows a
  /// reference-seeded row shows this, so a reader can tell a shipped default
  /// from their own figure at a glance.
  bool get isDefault => this == Source.seed;

  String get wire => this == Source.seed ? 'seed' : 'user';
}

/// The words the three headline figures are always shown under.
///
/// They are declared here AND on the wire: the service sends its own copy with
/// every report, and [Report.fromJson] takes the service's wording when there is
/// one. These are what the browser demonstration uses, and a test asserts the
/// two are the same string, so no screen can describe a figure in its own words.
class Labels {
  const Labels._();

  static const String span =
      'upper bound assuming every attempt runs to its timeout';
  static const String ceiling =
      'ceiling with no retry budget or circuit breaker configured';
  static const String budgeted =
      'sustained ceiling with the retry budgets declared in this file';
  static const String noBudget =
      'no retry budget is declared on any hop in this file, so there is no '
      'second, lower figure to print';

  /// The one label every row of the defaults corpus is shown under.
  static const String defaultsNotice =
      'commonly seen default — confirm in your own config';

  /// What a figure nobody could compute is rendered as.
  static const String unknown = '—';
}

/// One rule of the rule book.
class Rule {
  const Rule({
    required this.code,
    required this.title,
    required this.tier,
    required this.tierLabel,
    required this.tierInScale,
    required this.rationale,
    required this.leavesOpen,
    required this.active,
    required this.source,
  });

  final String code;
  final String title;
  final int tier;
  final String tierLabel;
  final bool tierInScale;
  final String rationale;
  final String leavesOpen;
  final bool active;
  final Source source;

  Rule copyWith({
    String? title,
    int? tier,
    String? tierLabel,
    bool? tierInScale,
    String? rationale,
    String? leavesOpen,
    bool? active,
    Source? source,
  }) =>
      Rule(
        code: code,
        title: title ?? this.title,
        tier: tier ?? this.tier,
        tierLabel: tierLabel ?? this.tierLabel,
        tierInScale: tierInScale ?? this.tierInScale,
        rationale: rationale ?? this.rationale,
        leavesOpen: leavesOpen ?? this.leavesOpen,
        active: active ?? this.active,
        source: source ?? this.source,
      );

  factory Rule.fromJson(Map<String, dynamic> json) => Rule(
        code: json['code'] as String,
        title: json['title'] as String,
        tier: (json['tier'] as num).toInt(),
        tierLabel: json['tierLabel'] as String? ?? '',
        tierInScale: json['tierInScale'] as bool? ?? true,
        rationale: json['rationale'] as String? ?? '',
        leavesOpen: json['leavesOpen'] as String? ?? '',
        active: json['active'] as bool? ?? true,
        source: Source.parse(json['source'] as String?),
      );
}

/// An edit to one rule. Every field is replaced.
class RuleUpdate {
  const RuleUpdate({
    required this.title,
    required this.tier,
    required this.rationale,
    required this.leavesOpen,
  });

  final String title;
  final int tier;
  final String rationale;
  final String leavesOpen;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'title': title,
        'tier': tier,
        'rationale': rationale,
        'leavesOpen': leavesOpen,
      };
}

/// One operational setting of the checker.
class Setting {
  const Setting({
    required this.key,
    required this.label,
    required this.unit,
    required this.valueInt,
    required this.source,
  });

  final String key;
  final String label;
  final String unit;
  final int valueInt;
  final Source source;

  Setting copyWith({int? valueInt, Source? source}) => Setting(
        key: key,
        label: label,
        unit: unit,
        valueInt: valueInt ?? this.valueInt,
        source: source ?? this.source,
      );

  factory Setting.fromJson(Map<String, dynamic> json) => Setting(
        key: json['key'] as String,
        label: json['label'] as String? ?? '',
        unit: json['unit'] as String? ?? '',
        valueInt: (json['valueInt'] as num).toInt(),
        source: Source.parse(json['source'] as String?),
      );
}

/// The setting keys the checker reads.
class SettingKeys {
  const SettingKeys._();

  static const String maxHops = 'max_hops';
  static const String maxFindings = 'max_findings_per_report';
  static const String maxFileBytes = 'max_file_bytes';
  static const String excerptChars = 'excerpt_chars';
  static const String fanoutFlagBP = 'fanout_flag_basis_points';
}

/// One row of the defaults corpus: a retry or timeout setting as a named piece
/// of software's own documentation states it.
///
/// Nothing in the arithmetic reads one of these. It is a prefilled starting
/// point for somebody writing a chain file, shown under [Labels.defaultsNotice],
/// with the sentence it came from and the page that sentence is on so it can be
/// checked rather than believed.
class ClientDefault {
  const ClientDefault({
    required this.code,
    required this.component,
    required this.settingName,
    required this.value,
    required this.docQuote,
    required this.docUrl,
    required this.verifiedOn,
    required this.note,
    required this.source,
  });

  final String code;
  final String component;
  final String settingName;
  final String value;
  final String docQuote;
  final String docUrl;
  final String verifiedOn;
  final String note;
  final Source source;

  ClientDefault copyWith({
    String? component,
    String? settingName,
    String? value,
    String? docQuote,
    String? docUrl,
    String? verifiedOn,
    String? note,
    Source? source,
  }) =>
      ClientDefault(
        code: code,
        component: component ?? this.component,
        settingName: settingName ?? this.settingName,
        value: value ?? this.value,
        docQuote: docQuote ?? this.docQuote,
        docUrl: docUrl ?? this.docUrl,
        verifiedOn: verifiedOn ?? this.verifiedOn,
        note: note ?? this.note,
        source: source ?? this.source,
      );

  factory ClientDefault.fromJson(Map<String, dynamic> json) => ClientDefault(
        code: json['code'] as String,
        component: json['component'] as String? ?? '',
        settingName: json['settingName'] as String? ?? '',
        value: json['value'] as String? ?? '',
        docQuote: json['docQuote'] as String? ?? '',
        docUrl: json['docUrl'] as String? ?? '',
        verifiedOn: json['verifiedOn'] as String? ?? '',
        note: json['note'] as String? ?? '',
        source: Source.parse(json['source'] as String?),
      );
}

/// An edit to one corpus row.
class ClientDefaultUpdate {
  const ClientDefaultUpdate({
    required this.component,
    required this.settingName,
    required this.value,
    required this.docQuote,
    required this.docUrl,
    required this.verifiedOn,
    required this.note,
  });

  final String component;
  final String settingName;
  final String value;
  final String docQuote;
  final String docUrl;
  final String verifiedOn;
  final String note;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'component': component,
        'settingName': settingName,
        'value': value,
        'docQuote': docQuote,
        'docUrl': docUrl,
        'verifiedOn': verifiedOn,
        'note': note,
      };
}

/// One thing the checker found, anchored to the line it is on.
///
/// [leavesOpen] travels with every finding everywhere. A finding that says only
/// what is wrong invites a reader to believe it settles more than it does.
class Finding {
  const Finding({
    required this.findingNo,
    required this.ruleCode,
    required this.line,
    required this.tier,
    required this.tierLabel,
    required this.hopPath,
    required this.excerpt,
    required this.detail,
    required this.ruleTitle,
    required this.leavesOpen,
  });

  final int findingNo;
  final String ruleCode;
  final int line;
  final int tier;
  final String tierLabel;
  final String hopPath;
  final String excerpt;
  final String detail;
  final String ruleTitle;
  final String leavesOpen;

  factory Finding.fromJson(Map<String, dynamic> json) => Finding(
        findingNo: (json['findingNo'] as num?)?.toInt() ?? 0,
        ruleCode: json['ruleCode'] as String,
        line: (json['line'] as num?)?.toInt() ?? 0,
        tier: (json['tier'] as num?)?.toInt() ?? 0,
        tierLabel: json['tierLabel'] as String? ?? '',
        hopPath: json['hopPath'] as String? ?? '',
        excerpt: json['excerpt'] as String? ?? '',
        detail: json['detail'] as String? ?? '',
        ruleTitle: json['ruleTitle'] as String? ?? '',
        leavesOpen: json['leavesOpen'] as String? ?? '',
      );
}

/// One line of a hop's working: the label, the arithmetic written out, and the
/// result.
class Term {
  const Term({required this.label, required this.working, required this.value});

  final String label;
  final String working;
  final String value;

  factory Term.fromJson(Map<String, dynamic> json) => Term(
        label: json['label'] as String? ?? '',
        working: json['working'] as String? ?? '',
        value: json['value'] as String? ?? '',
      );
}

/// One hop's figures and the working behind them.
class HopResult {
  const HopResult({
    required this.name,
    required this.line,
    required this.depth,
    required this.path,
    required this.attempts,
    required this.timeoutDisplay,
    required this.spanDisplay,
    required this.spanKnown,
    required this.demandDisplay,
    required this.demandKnown,
    required this.headroomDisplay,
    required this.headroomKnown,
    required this.inverted,
    required this.ceilingDisplay,
    required this.budgetedDisplay,
    required this.hasBudget,
    required this.budgetKind,
    required this.budgetPercent,
    required this.jitter,
    required this.usable,
    required this.terms,
  });

  final String name;
  final int line;
  final int depth;
  final String path;
  final int attempts;
  final String timeoutDisplay;
  final String spanDisplay;
  final bool spanKnown;
  final String demandDisplay;
  final bool demandKnown;
  final String headroomDisplay;
  final bool headroomKnown;
  final bool inverted;
  final String ceilingDisplay;
  final String budgetedDisplay;
  final bool hasBudget;
  final String budgetKind;
  final int budgetPercent;
  final String jitter;
  final bool usable;
  final List<Term> terms;

  factory HopResult.fromJson(Map<String, dynamic> json) => HopResult(
        name: json['name'] as String? ?? '',
        line: (json['line'] as num?)?.toInt() ?? 0,
        depth: (json['depth'] as num?)?.toInt() ?? 0,
        path: json['path'] as String? ?? '',
        attempts: (json['attempts'] as num?)?.toInt() ?? 1,
        timeoutDisplay: json['timeoutDisplay'] as String? ?? Labels.unknown,
        spanDisplay: json['spanDisplay'] as String? ?? Labels.unknown,
        spanKnown: json['spanKnown'] as bool? ?? false,
        demandDisplay: json['demandDisplay'] as String? ?? Labels.unknown,
        demandKnown: json['demandKnown'] as bool? ?? false,
        headroomDisplay: json['headroomDisplay'] as String? ?? Labels.unknown,
        headroomKnown: json['headroomKnown'] as bool? ?? false,
        inverted: json['inverted'] as bool? ?? false,
        ceilingDisplay: json['ceilingDisplay'] as String? ?? '',
        budgetedDisplay: json['budgetedDisplay'] as String? ?? '',
        hasBudget: json['hasBudget'] as bool? ?? false,
        budgetKind: json['budgetKind'] as String? ?? '',
        budgetPercent: (json['budgetPercent'] as num?)?.toInt() ?? 0,
        jitter: json['jitter'] as String? ?? '',
        usable: json['usable'] as bool? ?? false,
        terms: ((json['terms'] as List<dynamic>?) ?? <dynamic>[])
            .map((e) => Term.fromJson(e as Map<String, dynamic>))
            .toList(),
      );
}

/// One reading of one chain file.
class Report {
  const Report({
    required this.filename,
    required this.lineCount,
    required this.hopCount,
    required this.hops,
    required this.findings,
    required this.worstSpanDisplay,
    required this.worstSpanKnown,
    required this.spanLabel,
    required this.leafCeilingDisplay,
    required this.leafCeilingPath,
    required this.ceilingLabel,
    required this.ceilingClamped,
    required this.budgetedDisplay,
    required this.budgetedPath,
    required this.budgetedLabel,
    required this.budgetedClamped,
    required this.budgetDeclared,
    required this.noBudgetNote,
    required this.empty,
    required this.singleHop,
    required this.note,
    required this.truncated,
    required this.truncatedAt,
    required this.tooLarge,
    required this.rulesInForce,
  });

  final String filename;
  final int lineCount;
  final int hopCount;
  final List<HopResult> hops;
  final List<Finding> findings;
  final String worstSpanDisplay;
  final bool worstSpanKnown;
  final String spanLabel;
  final String leafCeilingDisplay;
  final String leafCeilingPath;
  final String ceilingLabel;
  final bool ceilingClamped;
  final String budgetedDisplay;
  final String budgetedPath;
  final String budgetedLabel;
  final bool budgetedClamped;
  final bool budgetDeclared;
  final String noBudgetNote;
  final bool empty;
  final bool singleHop;
  final String note;
  final bool truncated;
  final int truncatedAt;
  final bool tooLarge;
  final int rulesInForce;

  factory Report.fromJson(Map<String, dynamic> json) => Report(
        filename: json['filename'] as String? ?? '',
        lineCount: (json['lineCount'] as num?)?.toInt() ?? 0,
        hopCount: (json['hopCount'] as num?)?.toInt() ?? 0,
        hops: ((json['nodes'] as List<dynamic>?) ?? <dynamic>[])
            .map((e) => HopResult.fromJson(e as Map<String, dynamic>))
            .toList(),
        findings: ((json['findings'] as List<dynamic>?) ?? <dynamic>[])
            .map((e) => Finding.fromJson(e as Map<String, dynamic>))
            .toList(),
        worstSpanDisplay: json['worstSpanDisplay'] as String? ?? Labels.unknown,
        worstSpanKnown: json['worstSpanKnown'] as bool? ?? false,
        spanLabel: json['spanLabel'] as String? ?? Labels.span,
        leafCeilingDisplay: json['leafCeilingDisplay'] as String? ?? '',
        leafCeilingPath: json['leafCeilingPath'] as String? ?? '',
        ceilingLabel: json['ceilingLabel'] as String? ?? Labels.ceiling,
        ceilingClamped: json['ceilingClamped'] as bool? ?? false,
        budgetedDisplay: json['budgetedDisplay'] as String? ?? Labels.unknown,
        budgetedPath: json['budgetedPath'] as String? ?? '',
        budgetedLabel: json['budgetedLabel'] as String? ?? Labels.budgeted,
        budgetedClamped: json['budgetedClamped'] as bool? ?? false,
        budgetDeclared: json['budgetDeclared'] as bool? ?? false,
        noBudgetNote: json['noBudgetNote'] as String? ?? Labels.noBudget,
        empty: json['empty'] as bool? ?? false,
        singleHop: json['singleHop'] as bool? ?? false,
        note: json['note'] as String? ?? '',
        truncated: json['truncated'] as bool? ?? false,
        truncatedAt: (json['truncatedAt'] as num?)?.toInt() ?? 0,
        tooLarge: json['tooLarge'] as bool? ?? false,
        rulesInForce: (json['rulesInForce'] as num?)?.toInt() ?? 0,
      );
}

/// A saved reading.
class Run {
  const Run({
    required this.id,
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.sourceText,
    required this.lineCount,
    required this.hopCount,
    required this.findingCount,
    required this.worstSpanDisplay,
    required this.spanLabel,
    required this.leafCeilingDisplay,
    required this.leafCeilingPath,
    required this.ceilingLabel,
    required this.budgetedDisplay,
    required this.budgetedLabel,
    required this.budgetDeclared,
    required this.noBudgetNote,
    required this.findings,
  });

  /// Marks a saved run as made up.
  ///
  /// db/seed/demo.sql gives every run it writes this prefix, and the interface
  /// shows a SAMPLE marker on any run whose reference carries it. The Go side
  /// declares the same string in backend/domain, and the gate fails if the two
  /// disagree. A run somebody saves themselves is refused if it starts with
  /// this, so nothing of theirs is ever shown back to them as fiction.
  static const String sampleReferencePrefix = 'DEMO-';

  final int id;
  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String sourceText;
  final int lineCount;
  final int hopCount;
  final int findingCount;
  final String worstSpanDisplay;
  final String spanLabel;
  final String leafCeilingDisplay;
  final String leafCeilingPath;
  final String ceilingLabel;
  final String budgetedDisplay;
  final String budgetedLabel;
  final bool budgetDeclared;
  final String noBudgetNote;
  final List<Finding> findings;

  /// Whether this run came from the demo seed.
  bool get isSample =>
      reference.toUpperCase().startsWith(sampleReferencePrefix);

  factory Run.fromJson(Map<String, dynamic> json) => Run(
        id: (json['id'] as num).toInt(),
        reference: json['reference'] as String,
        title: json['title'] as String? ?? '',
        filename: json['filename'] as String? ?? '',
        runDate: json['runDate'] as String? ?? '',
        sourceText: json['sourceText'] as String? ?? '',
        lineCount: (json['lineCount'] as num?)?.toInt() ?? 0,
        hopCount: (json['hopCount'] as num?)?.toInt() ?? 0,
        findingCount: (json['findingCount'] as num?)?.toInt() ?? 0,
        worstSpanDisplay: json['worstSpanDisplay'] as String? ?? Labels.unknown,
        spanLabel: json['spanLabel'] as String? ?? Labels.span,
        leafCeilingDisplay: json['leafCeilingDisplay'] as String? ?? '',
        leafCeilingPath: json['leafCeilingPath'] as String? ?? '',
        ceilingLabel: json['ceilingLabel'] as String? ?? Labels.ceiling,
        budgetedDisplay: json['budgetedDisplay'] as String? ?? Labels.unknown,
        budgetedLabel: json['budgetedLabel'] as String? ?? Labels.budgeted,
        budgetDeclared: json['budgetDeclared'] as bool? ?? false,
        noBudgetNote: json['noBudgetNote'] as String? ?? Labels.noBudget,
        findings: ((json['findings'] as List<dynamic>?) ?? <dynamic>[])
            .map((e) => Finding.fromJson(e as Map<String, dynamic>))
            .toList(),
      );
}

/// A run somebody asked to keep.
class RunDraft {
  const RunDraft({
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.source,
  });

  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String source;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'reference': reference,
        'title': title,
        'filename': filename,
        'runDate': runDate,
        'source': source,
      };
}
