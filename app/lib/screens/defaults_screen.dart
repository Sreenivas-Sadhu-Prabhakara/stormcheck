import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';

/// The defaults corpus: a value to check your own configuration against before
/// you type a number into a chain file.
///
/// Two things this screen says out loud, because both are easy to assume and
/// both would be wrong:
///
///   * nothing on this screen is read by the arithmetic. No figure in a report
///     was ever computed from a row here, so a row that has gone stale cannot
///     make a report wrong;
///   * every row is a starting point, not an authority. The sentence it came
///     from is on the screen, the page that sentence is on is on the screen, and
///     the day somebody opened that page is on the screen, so it can be checked
///     rather than believed.
class DefaultsScreen extends StatefulWidget {
  const DefaultsScreen({required this.client, super.key});

  final ApiClient client;

  @override
  State<DefaultsScreen> createState() => _DefaultsScreenState();
}

class _DefaultsScreenState extends State<DefaultsScreen> {
  List<ClientDefault> _rows = <ClientDefault>[];
  String? _error;
  bool _busy = true;
  final Map<String, String> _rowErrors = <String, String>{};

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final rows = await widget.client.listDefaults();
      if (!mounted) return;
      setState(() {
        _rows = rows;
        _busy = false;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _busy = false;
      });
    }
  }

  Future<void> _setValue(ClientDefault row, String raw) async {
    try {
      final updated = await widget.client.updateDefault(
        row.code,
        ClientDefaultUpdate(
          component: row.component,
          settingName: row.settingName,
          value: raw.trim(),
          docQuote: row.docQuote,
          docUrl: row.docUrl,
          verifiedOn: row.verifiedOn,
          note: row.note,
        ),
      );
      if (!mounted) return;
      setState(() {
        _rowErrors.remove(row.code);
        _rows = <ClientDefault>[
          for (final r in _rows) r.code == updated.code ? updated : r,
        ];
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() =>
          _rowErrors[row.code] = e.forField('value') ?? e.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    if (_error != null) {
      return ErrorPanel(message: _error!, onRetry: _load);
    }
    if (_busy) {
      return const Center(child: CircularProgressIndicator());
    }

    final byComponent = <String, List<ClientDefault>>{};
    for (final row in _rows) {
      byComponent.putIfAbsent(row.component, () => <ClientDefault>[]).add(row);
    }
    final components = byComponent.keys.toList()..sort();

    return ListView(
      padding: const EdgeInsets.all(16),
      children: <Widget>[
        Text('Values to check against',
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        const SizedBox(height: 4),
        Text(
          Labels.defaultsNotice,
          key: const Key('defaults-notice'),
          style: TextStyle(
              color: palette.onSurface, fontWeight: FontWeight.w600),
        ),
        const SizedBox(height: 6),
        Text(
          'Nothing on this screen is read when a chain file is read. Every '
          'figure in a report comes from the file you typed, so a row here that '
          'has gone out of date cannot make a report wrong — it can only send '
          'you to the wrong page. Each one carries the sentence it came from, '
          'the page that sentence is on, and the day that page was opened.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 16),
        for (final component in components) ...<Widget>[
          Padding(
            padding: const EdgeInsets.only(top: 8, bottom: 4),
            child: Text(component,
                style: TextStyle(
                    color: palette.onSurface,
                    fontWeight: FontWeight.w700,
                    fontSize: 16)),
          ),
          for (final row in byComponent[component]!)
            Card(
              key: Key('default-${row.code}'),
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: <Widget>[
                    Row(
                      children: <Widget>[
                        Expanded(
                          child: Text(row.settingName,
                              style: TextStyle(
                                  color: palette.onSurface,
                                  fontWeight: FontWeight.w600)),
                        ),
                        ProvenanceChip(source: row.source),
                      ],
                    ),
                    const SizedBox(height: 8),
                    TextFormField(
                      key: Key('default-field-${row.code}'),
                      initialValue: row.value,
                      style: figureStyle,
                      decoration: InputDecoration(
                        labelText: 'value',
                        helperText: Labels.defaultsNotice,
                        errorText: _rowErrors[row.code],
                      ),
                      onFieldSubmitted: (v) => _setValue(row, v),
                    ),
                    const SizedBox(height: 10),
                    Text('"${row.docQuote}"',
                        style: TextStyle(
                            color: palette.onSurface,
                            fontStyle: FontStyle.italic)),
                    const SizedBox(height: 4),
                    SelectableText(row.docUrl,
                        style:
                            TextStyle(color: palette.primary, fontSize: 12)),
                    Text('read on ${row.verifiedOn}',
                        style: TextStyle(
                            color: palette.mutedText, fontSize: 12)),
                    if (row.note.isNotEmpty) ...<Widget>[
                      const SizedBox(height: 6),
                      Text(row.note,
                          style: TextStyle(color: palette.mutedText)),
                    ],
                  ],
                ),
              ),
            ),
        ],
      ],
    );
  }
}
