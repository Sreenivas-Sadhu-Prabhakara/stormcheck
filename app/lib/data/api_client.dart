import '../domain/models.dart';

/// Everything the screens need from the service, declared once.
///
/// There are two implementations behind this one interface: [HttpApiClient],
/// which talks to the Go binary on localhost, and [DemoApiClient], which is an
/// in-memory Dart implementation seeded with the same values as
/// db/seed/reference.sql and db/seed/demo.sql. The screens are identical in
/// both; nothing above this line knows which one it has.
abstract class ApiClient {
  /// The rule book, ordered by code. Retired rules are included only when
  /// [includeRetired] is true.
  Future<List<Rule>> listRules({bool includeRetired = false});

  /// Replaces the editable fields of one rule. The write marks the row as the
  /// reader's, permanently: the next reference seed will not touch it again,
  /// and nothing anywhere sets a row back to a shipped default.
  Future<Rule> updateRule(String code, RuleUpdate update);

  /// Retires or restores one rule. A retired rule reports nothing at all, so
  /// switching one off here stops its findings on the very next reading.
  Future<Rule> setRuleActive(String code, {required bool active});

  /// The checker's operational settings, ordered by key.
  Future<List<Setting>> listSettings();

  /// Replaces one setting's value and marks the row as the reader's.
  Future<Setting> updateSetting(String key, int valueInt);

  /// The defaults corpus, ordered by code.
  ///
  /// Nothing in the arithmetic reads this. It is a prefilled starting point for
  /// somebody writing a chain file, and every row carries the sentence it came
  /// from and the page that sentence is on.
  Future<List<ClientDefault>> listDefaults();

  /// Replaces one corpus row and marks it as the reader's.
  Future<ClientDefault> updateDefault(String code, ClientDefaultUpdate update);

  /// Reads a chain file without saving it.
  Future<Report> analyse({required String filename, required String source});

  /// Saved readings, newest first, without their findings. A [limit] of zero
  /// means the service's own default.
  Future<List<Run>> listRuns({int limit = 0});

  /// One saved reading with its findings.
  Future<Run> getRun(int id);

  /// Reads a chain file and keeps the reading.
  Future<Run> createRun(RunDraft draft);
}

/// A request the service refused.
///
/// [fieldErrors] is the service's own `{"errors":{"field":"message"}}` body, so
/// a form can put each message against the input that caused it instead of
/// showing one lump of text. [statusCode] is 0 when the request never reached
/// the service at all.
class ApiException implements Exception {
  ApiException(this.statusCode, this.fieldErrors);

  /// A failure that is nobody's field: the service could not be reached.
  ApiException.unreachable(String message)
      : statusCode = 0,
        fieldErrors = <String, String>{'request': message};

  final int statusCode;
  final Map<String, String> fieldErrors;

  /// Whether the service could not be reached at all.
  bool get isUnreachable => statusCode == 0;

  /// The message for [field], or null if that field was not the problem.
  String? forField(String field) => fieldErrors[field];

  /// Every message, in a stable order, for a summary line.
  @override
  String toString() {
    final keys = fieldErrors.keys.toList()..sort();
    return keys.map((k) => '${fieldErrors[k]}').join(' ');
  }
}
