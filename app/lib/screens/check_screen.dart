import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/figures.dart';

/// Type a chain file in, read it, and see every figure with the arithmetic that
/// produced it.
class CheckScreen extends StatefulWidget {
  const CheckScreen({
    required this.client,
    required this.rulesRevision,
    required this.onRunSaved,
    this.initialSource,
    super.key,
  });

  final ApiClient client;

  /// Bumped whenever the rule book or a setting is written. A reading is redone
  /// when it changes, so a report is never left on screen under a rule book
  /// that has since been edited.
  final int rulesRevision;

  final VoidCallback onRunSaved;

  /// A chain file to start with, used when a saved reading is opened.
  final String? initialSource;

  @override
  State<CheckScreen> createState() => _CheckScreenState();
}

/// The chain file the screen opens with.
///
/// It is an example of the format and nothing more: the numbers in it are made
/// up, and the report it produces says so by being a report about this text.
const String startingChain = '''
# One hop per line. Indentation says who calls whom.
# Replace these with your own numbers — nothing here is a recommendation.
gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full
  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%
    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none
    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full
''';

class _CheckScreenState extends State<CheckScreen> {
  late final TextEditingController _source =
      TextEditingController(text: widget.initialSource ?? startingChain);
  final TextEditingController _filename =
      TextEditingController(text: 'chain.txt');
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _title = TextEditingController();

  Report? _report;
  String? _error;
  Map<String, String> _saveErrors = <String, String>{};
  bool _busy = false;
  bool _showWorking = true;
  String _saved = '';

  @override
  void initState() {
    super.initState();
    _read();
  }

  @override
  void didUpdateWidget(CheckScreen old) {
    super.didUpdateWidget(old);
    if (old.rulesRevision != widget.rulesRevision) {
      _read();
    }
  }

  @override
  void dispose() {
    _source.dispose();
    _filename.dispose();
    _reference.dispose();
    _title.dispose();
    super.dispose();
  }

  Future<void> _read() async {
    setState(() {
      _busy = true;
      _error = null;
      _saved = '';
    });
    try {
      final report = await widget.client.analyse(
        filename: _filename.text.trim().isEmpty ? 'chain' : _filename.text.trim(),
        source: _source.text,
      );
      if (!mounted) return;
      setState(() {
        _report = report;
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

  Future<void> _save() async {
    setState(() {
      _busy = true;
      _saveErrors = <String, String>{};
      _saved = '';
    });
    final now = DateTime.now();
    final date = '${now.year.toString().padLeft(4, '0')}-'
        '${now.month.toString().padLeft(2, '0')}-'
        '${now.day.toString().padLeft(2, '0')}';
    try {
      final run = await widget.client.createRun(RunDraft(
        reference: _reference.text.trim(),
        title: _title.text.trim(),
        filename:
            _filename.text.trim().isEmpty ? 'chain' : _filename.text.trim(),
        runDate: date,
        source: _source.text,
      ));
      if (!mounted) return;
      setState(() {
        _busy = false;
        _saved = 'Kept as ${run.reference}.';
        _reference.clear();
        _title.clear();
      });
      widget.onRunSaved();
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _saveErrors = e.fieldErrors;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final report = _report;

    if (_error != null) {
      return ErrorPanel(message: _error!, onRetry: _read);
    }

    return ListView(
      padding: const EdgeInsets.all(16),
      children: <Widget>[
        Text('The chain',
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        const SizedBox(height: 4),
        Text(
          'One hop per line, indented under the hop that calls it. '
          'timeout is per attempt; attempts is the total number of tries.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const Key('chain-source'),
          controller: _source,
          maxLines: 10,
          minLines: 6,
          style: const TextStyle(
              fontFamily: 'monospace', fontFamilyFallback: <String>['Courier']),
          decoration: const InputDecoration(
            labelText: 'chain file',
            alignLabelWithHint: true,
          ),
        ),
        const SizedBox(height: 12),
        Row(
          children: <Widget>[
            Expanded(
              child: TextField(
                controller: _filename,
                decoration: const InputDecoration(labelText: 'called'),
              ),
            ),
            const SizedBox(width: 12),
            FilledButton(
              key: const Key('read-button'),
              onPressed: _busy ? null : _read,
              child: const Text('Read it'),
            ),
          ],
        ),
        const SizedBox(height: 20),
        if (report != null) ..._reportBody(context, report),
      ],
    );
  }

  List<Widget> _reportBody(BuildContext context, Report report) {
    final palette = AppTheme.of(context);
    return <Widget>[
      if (report.tooLarge || report.empty || report.singleHop)
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: Text(report.note,
              key: const Key('report-note'),
              style: TextStyle(color: palette.mutedText)),
        ),
      HeadlineFigure(
        key: const Key('worst-span'),
        heading: 'WORST-CASE SPAN',
        value: report.worstSpanDisplay,
        label: report.spanLabel,
      ),
      const SizedBox(height: 10),
      HeadlineFigure(
        key: const Key('leaf-ceiling'),
        heading: 'LEAF FAN-OUT',
        value: report.leafCeilingDisplay,
        at: report.leafCeilingPath,
        label: report.ceilingLabel,
        footnote: report.ceilingClamped
            ? 'That figure reached the largest multiplier this app carries and '
                'was held there.'
            : '',
      ),
      const SizedBox(height: 10),
      // The second line the amendment makes non-optional. With no budget
      // declared anywhere there is no figure at all, and the note says why
      // rather than leaving the first one standing on its own.
      HeadlineFigure(
        key: const Key('budgeted-ceiling'),
        heading: 'WITH THE BUDGETS DECLARED',
        value: report.budgetedDisplay,
        at: report.budgetDeclared ? report.budgetedPath : '',
        label: report.budgetDeclared ? report.budgetedLabel : report.noBudgetNote,
        footnote: report.budgetedClamped
            ? 'That figure reached the largest multiplier this app carries and '
                'was held there.'
            : '',
      ),
      const SizedBox(height: 20),
      Row(
        children: <Widget>[
          Expanded(
            child: Text(
              report.findings.isEmpty
                  ? 'Nothing found in ${report.hopCount} hop(s), under '
                      '${report.rulesInForce} rule(s).'
                  : '${report.findings.length} finding(s) in '
                      '${report.hopCount} hop(s), under '
                      '${report.rulesInForce} rule(s).',
              key: const Key('finding-count'),
              style: TextStyle(
                  color: palette.onSurface, fontWeight: FontWeight.w700),
            ),
          ),
          TextButton(
            onPressed: () => setState(() => _showWorking = !_showWorking),
            child: Text(_showWorking ? 'Hide the working' : 'Show the working'),
          ),
        ],
      ),
      if (report.truncated)
        Padding(
          padding: const EdgeInsets.only(top: 6),
          child: Text(
            'This list stops at ${report.truncatedAt} findings; it is not the '
            'whole list.',
            style: TextStyle(color: palette.invertedText),
          ),
        ),
      const SizedBox(height: 8),
      for (final f in report.findings) FindingCard(finding: f),
      if (_showWorking) ...<Widget>[
        const SizedBox(height: 16),
        Text('How each hop was worked out',
            style: TextStyle(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        Text(
          'Every figure above is one of these sums. Nothing is hidden behind a '
          'step this page does not show.',
          style: TextStyle(color: palette.mutedText),
        ),
        for (final hop in report.hops) HopWorking(hop: hop),
      ],
      const SizedBox(height: 24),
      Text('Keep this reading',
          style:
              TextStyle(color: palette.onSurface, fontWeight: FontWeight.w700)),
      const SizedBox(height: 4),
      Text(
        'The chain file is kept with it, so the reading can be re-derived from '
        'the bytes it was made from.',
        style: TextStyle(color: palette.mutedText),
      ),
      const SizedBox(height: 10),
      TextField(
        key: const Key('run-reference'),
        controller: _reference,
        decoration: InputDecoration(
          labelText: 'reference',
          errorText: _saveErrors['reference'],
        ),
      ),
      const SizedBox(height: 10),
      TextField(
        key: const Key('run-title'),
        controller: _title,
        decoration: InputDecoration(
          labelText: 'what this chain is',
          errorText: _saveErrors['title'],
        ),
      ),
      const SizedBox(height: 10),
      Row(
        children: <Widget>[
          FilledButton(
            key: const Key('save-button'),
            onPressed: _busy ? null : _save,
            child: const Text('Keep it'),
          ),
          const SizedBox(width: 12),
          if (_saved.isNotEmpty)
            Text(_saved, style: TextStyle(color: palette.ownChipText)),
          if (_saveErrors['source'] != null)
            Expanded(
              child: Text(_saveErrors['source']!,
                  style: TextStyle(color: palette.errorText)),
            ),
        ],
      ),
    ];
  }
}
