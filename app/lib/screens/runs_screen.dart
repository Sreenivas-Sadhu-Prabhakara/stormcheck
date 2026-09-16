import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/figures.dart';
import '../widgets/provenance_chip.dart';

/// The readings that were kept, and what each one said on the day.
///
/// A saved reading is a snapshot: editing a rule changes what the NEXT reading
/// says, never what an old one said. That is why the findings here carry the
/// wording they were produced under rather than joining to the rule book now.
class RunsScreen extends StatefulWidget {
  const RunsScreen({
    required this.client,
    required this.runsRevision,
    super.key,
  });

  final ApiClient client;
  final int runsRevision;

  @override
  State<RunsScreen> createState() => _RunsScreenState();
}

class _RunsScreenState extends State<RunsScreen> {
  List<Run> _runs = <Run>[];
  Run? _open;
  String? _error;
  bool _busy = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(RunsScreen old) {
    super.didUpdateWidget(old);
    if (old.runsRevision != widget.runsRevision) {
      _load();
    }
  }

  Future<void> _load() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final runs = await widget.client.listRuns();
      if (!mounted) return;
      setState(() {
        _runs = runs;
        _busy = false;
        _open = null;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.toString();
        _busy = false;
      });
    }
  }

  Future<void> _openRun(Run summary) async {
    try {
      final full = await widget.client.getRun(summary.id);
      if (!mounted) return;
      setState(() => _open = full);
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() => _error = e.toString());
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

    final open = _open;
    final anySample = _runs.any((r) => r.isSample);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        // The banner stays up while any made-up reading is on screen. It says
        // where the rows came from and stops there: there is no delete in this
        // app, so an instruction to remove them would be a false claim.
        if (anySample) const SampleDataBanner(),
        Expanded(
          child: open == null
              ? _list(context, palette)
              : _detail(context, palette, open),
        ),
      ],
    );
  }

  Widget _list(BuildContext context, AppPalette palette) {
    if (_runs.isEmpty) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            'Nothing kept yet. Read a chain file and keep the reading, and it '
            'will be here.',
            textAlign: TextAlign.center,
            style: TextStyle(color: palette.mutedText),
          ),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(16),
      children: <Widget>[
        for (final run in _runs)
          Card(
            child: ListTile(
              key: Key('run-${run.reference}'),
              onTap: () => _openRun(run),
              title: Row(
                children: <Widget>[
                  Expanded(
                    child: Text('${run.reference} — ${run.title}',
                        style: TextStyle(
                            color: palette.onSurface,
                            fontWeight: FontWeight.w600)),
                  ),
                  if (run.isSample)
                    Container(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 8, vertical: 2),
                      decoration: BoxDecoration(
                        color: palette.sampleBannerBackground,
                        borderRadius: BorderRadius.circular(999),
                        border:
                            Border.all(color: palette.sampleBannerText),
                      ),
                      child: Text('SAMPLE',
                          style: TextStyle(
                              color: palette.sampleBannerText,
                              fontSize: 12,
                              fontWeight: FontWeight.w700)),
                    ),
                ],
              ),
              subtitle: Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text(
                  '${run.runDate} · ${run.hopCount} hop(s) · '
                  '${run.findingCount} finding(s) · span ${run.worstSpanDisplay} · '
                  'fan-out ${run.leafCeilingDisplay}',
                  style: TextStyle(color: palette.mutedText),
                ),
              ),
            ),
          ),
      ],
    );
  }

  Widget _detail(BuildContext context, AppPalette palette, Run run) {
    return ListView(
      padding: const EdgeInsets.all(16),
      children: <Widget>[
        TextButton.icon(
          onPressed: () => setState(() => _open = null),
          icon: const Icon(Icons.arrow_back),
          label: const Text('All readings'),
        ),
        const SizedBox(height: 8),
        Text('${run.reference} — ${run.title}',
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        Text('${run.filename} · read on ${run.runDate}',
            style: TextStyle(color: palette.mutedText)),
        const SizedBox(height: 16),
        HeadlineFigure(
          heading: 'WORST-CASE SPAN',
          value: run.worstSpanDisplay,
          label: run.spanLabel,
        ),
        const SizedBox(height: 10),
        HeadlineFigure(
          heading: 'LEAF FAN-OUT',
          value: run.leafCeilingDisplay,
          at: run.leafCeilingPath,
          label: run.ceilingLabel,
        ),
        const SizedBox(height: 10),
        HeadlineFigure(
          heading: 'WITH THE BUDGETS DECLARED',
          value: run.budgetedDisplay,
          label: run.budgetDeclared ? run.budgetedLabel : run.noBudgetNote,
        ),
        const SizedBox(height: 20),
        Text('The file it was read from',
            style: TextStyle(
                color: palette.onSurface, fontWeight: FontWeight.w700)),
        const SizedBox(height: 6),
        Container(
          width: double.infinity,
          padding: const EdgeInsets.all(10),
          decoration: BoxDecoration(
            border: Border.all(color: palette.border),
            borderRadius: BorderRadius.circular(8),
          ),
          child: SelectableText(
            run.sourceText,
            style: const TextStyle(
                fontFamily: 'monospace',
                fontFamilyFallback: <String>['Courier']),
          ),
        ),
        const SizedBox(height: 20),
        Text(
          run.findings.isEmpty
              ? 'Nothing was found in this file.'
              : '${run.findings.length} finding(s), in the words the rule book '
                  'carried on the day this was read.',
          style:
              TextStyle(color: palette.onSurface, fontWeight: FontWeight.w700),
        ),
        const SizedBox(height: 8),
        for (final f in run.findings) FindingCard(finding: f),
      ],
    );
  }
}
