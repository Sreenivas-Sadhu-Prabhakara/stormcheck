import 'dart:convert';
import 'dart:io' show HttpClient, HttpClientResponse, ContentType;

import '../domain/models.dart';
import 'api_client.dart';

/// Talks to the Go service on localhost.
///
/// It uses dart:io's own HTTP client rather than a package, so the app has no
/// dependency outside the SDK. The base address defaults to the one the binary
/// listens on; nothing here reaches anything but that.
class HttpApiClient implements ApiClient {
  HttpApiClient({String baseUrl = 'http://127.0.0.1:8080', HttpClient? client})
      : _base = Uri.parse(baseUrl),
        _client = client ?? HttpClient();

  final Uri _base;
  final HttpClient _client;

  Uri _uri(String path, [Map<String, String>? query]) =>
      _base.replace(path: path, queryParameters: query);

  Future<dynamic> _send(String method, Uri uri, [Object? body]) async {
    late HttpClientResponse response;
    try {
      final request = await _client.openUrl(method, uri);
      request.headers.contentType = ContentType.json;
      if (body != null) {
        request.write(jsonEncode(body));
      }
      response = await request.close();
    } on Object catch (e) {
      throw ApiException.unreachable(
          'stormcheck is not answering on ${_base.host}:${_base.port} ($e). '
          'Start it and try again.');
    }
    final text = await response.transform(utf8.decoder).join();
    final decoded = text.isEmpty ? null : jsonDecode(text);
    if (response.statusCode >= 200 && response.statusCode < 300) {
      return decoded;
    }
    final errors = <String, String>{};
    if (decoded is Map<String, dynamic> && decoded['errors'] is Map) {
      (decoded['errors'] as Map).forEach((k, v) {
        errors['$k'] = '$v';
      });
    }
    if (errors.isEmpty) {
      errors['request'] = 'the request was refused (${response.statusCode})';
    }
    throw ApiException(response.statusCode, errors);
  }

  @override
  Future<List<Rule>> listRules({bool includeRetired = false}) async {
    final body = await _send(
      'GET',
      _uri('/api/rules', includeRetired ? {'includeRetired': 'true'} : null),
    ) as Map<String, dynamic>;
    return (body['rules'] as List<dynamic>)
        .map((e) => Rule.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  @override
  Future<Rule> updateRule(String code, RuleUpdate update) async {
    final body = await _send('PUT', _uri('/api/rules/$code'), update.toJson());
    return Rule.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<Rule> setRuleActive(String code, {required bool active}) async {
    final body = await _send(
        'PUT', _uri('/api/rules/$code/active'), <String, dynamic>{'active': active});
    return Rule.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<List<Setting>> listSettings() async {
    final body = await _send('GET', _uri('/api/settings')) as Map<String, dynamic>;
    return (body['settings'] as List<dynamic>)
        .map((e) => Setting.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final body = await _send(
        'PUT', _uri('/api/settings/$key'), <String, dynamic>{'valueInt': valueInt});
    return Setting.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<List<ClientDefault>> listDefaults() async {
    final body = await _send('GET', _uri('/api/defaults')) as Map<String, dynamic>;
    return (body['defaults'] as List<dynamic>)
        .map((e) => ClientDefault.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  @override
  Future<ClientDefault> updateDefault(
      String code, ClientDefaultUpdate update) async {
    final body =
        await _send('PUT', _uri('/api/defaults/$code'), update.toJson());
    return ClientDefault.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<Report> analyse(
      {required String filename, required String source}) async {
    final body = await _send('POST', _uri('/api/analyse'),
        <String, dynamic>{'filename': filename, 'source': source});
    return Report.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<List<Run>> listRuns({int limit = 0}) async {
    final body = await _send('GET',
            _uri('/api/runs', limit > 0 ? {'limit': '$limit'} : null))
        as Map<String, dynamic>;
    return (body['runs'] as List<dynamic>)
        .map((e) => Run.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  @override
  Future<Run> getRun(int id) async {
    final body = await _send('GET', _uri('/api/runs/$id'));
    return Run.fromJson(body as Map<String, dynamic>);
  }

  @override
  Future<Run> createRun(RunDraft draft) async {
    final body = await _send('POST', _uri('/api/runs'), draft.toJson());
    return Run.fromJson(body as Map<String, dynamic>);
  }
}
