import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';

/// The rule book and the checker's settings.
///
/// Both are reference-seeded, so both show whether a row is still the wording
/// this app shipped with or something the reader wrote. A rule switched off here
/// reports nothing at all from the next reading on — the rule book governs the
/// checker, not the other way round.
class RuleBookScreen extends StatefulWidget {
  const RuleBookScreen({
    required this.client,
    required this.onChanged,
    super.key,
  });

  final ApiClient client;
  final VoidCallback onChanged;

  @override
  State<RuleBookScreen> createState() => _RuleBookScreenState();
}

class _RuleBookScreenState extends State<RuleBookScreen> {
  List<Rule> _rules = <Rule>[];
  List<Setting> _settings = <Setting>[];
  String? _error;
  bool _busy = true;
  final Map<String, String> _settingErrors = <String, String>{};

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
      final rules = await widget.client.listRules(includeRetired: true);
      final settings = await widget.client.listSettings();
      if (!mounted) return;
      setState(() {
        _rules = rules;
        _settings = settings;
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

  Future<void> _toggle(Rule rule, bool active) async {
    try {
      final updated =
          await widget.client.setRuleActive(rule.code, active: active);
      if (!mounted) return;
      setState(() {
        _rules = <Rule>[
          for (final r in _rules) r.code == updated.code ? updated : r,
        ];
      });
      widget.onChanged();
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() => _error = e.toString());
    }
  }

  Future<void> _setValue(Setting setting, String raw) async {
    final value = int.tryParse(raw.trim());
    if (value == null) {
      setState(() =>
          _settingErrors[setting.key] = 'this is a whole number, nothing else');
      return;
    }
    try {
      final updated = await widget.client.updateSetting(setting.key, value);
      if (!mounted) return;
      setState(() {
        _settingErrors.remove(setting.key);
        _settings = <Setting>[
          for (final s in _settings) s.key == updated.key ? updated : s,
        ];
      });
      widget.onChanged();
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() => _settingErrors[setting.key] =
          e.forField('valueInt') ?? e.toString());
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

    return ListView(
      padding: const EdgeInsets.all(16),
      children: <Widget>[
        Text('The rule book',
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        const SizedBox(height: 4),
        Text(
          'Every finding this app can report has a row here. Switch one off and '
          'the findings it explained stop on the next reading. Nothing here '
          'cites anybody: these are this app\'s own judgments about arithmetic '
          'it does itself.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 12),
        for (final rule in _rules)
          Card(
            key: Key('rule-${rule.code}'),
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      Expanded(
                        child: Text(rule.code,
                            style: figureStyle.copyWith(
                                color: palette.onSurface)),
                      ),
                      ProvenanceChip(source: rule.source),
                      const SizedBox(width: 8),
                      Switch(
                        key: Key('rule-switch-${rule.code}'),
                        value: rule.active,
                        onChanged: (v) => _toggle(rule, v),
                      ),
                    ],
                  ),
                  Text(
                    'tier ${rule.tier} · ${rule.tierLabel}'
                    '${rule.tierInScale ? '' : ' (outside the four-step scale)'}',
                    style: TextStyle(color: palette.mutedText, fontSize: 12),
                  ),
                  const SizedBox(height: 6),
                  Text(rule.title,
                      style: TextStyle(
                          color: palette.onSurface,
                          fontWeight: FontWeight.w600)),
                  const SizedBox(height: 6),
                  Text(rule.rationale,
                      style: TextStyle(color: palette.mutedText)),
                  const SizedBox(height: 6),
                  Text('leaves open: ${rule.leavesOpen}',
                      style: TextStyle(color: palette.mutedText)),
                  if (rule.source.isDefault) ...<Widget>[
                    const SizedBox(height: 6),
                    Text(ProvenanceChip.defaultExplanation,
                        style: TextStyle(
                            color: palette.mutedText, fontSize: 12)),
                  ],
                ],
              ),
            ),
          ),
        const SizedBox(height: 24),
        Text('What the checker is allowed to do',
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        const SizedBox(height: 4),
        Text(
          'Five round numbers, picked so a report stays readable. They are drawn '
          'from nothing and none of them is a recommendation.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 12),
        for (final setting in _settings)
          Card(
            key: Key('setting-${setting.key}'),
            child: Padding(
              padding: const EdgeInsets.all(12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      Expanded(
                        child: Text(setting.label,
                            style: TextStyle(
                                color: palette.onSurface,
                                fontWeight: FontWeight.w600)),
                      ),
                      ProvenanceChip(source: setting.source),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Row(
                    children: <Widget>[
                      SizedBox(
                        width: 160,
                        child: TextFormField(
                          key: Key('setting-field-${setting.key}'),
                          initialValue: '${setting.valueInt}',
                          keyboardType: TextInputType.number,
                          style: figureStyle,
                          decoration: InputDecoration(
                            labelText: setting.unit,
                            errorText: _settingErrors[setting.key],
                          ),
                          onFieldSubmitted: (v) => _setValue(setting, v),
                        ),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(
                          setting.source.isDefault
                              ? ProvenanceChip.defaultExplanation
                              : 'Your figure. The next version will not touch it.',
                          style: TextStyle(
                              color: palette.mutedText, fontSize: 12),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}
