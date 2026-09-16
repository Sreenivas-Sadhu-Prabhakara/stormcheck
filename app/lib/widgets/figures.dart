import 'package:flutter/material.dart';

import '../domain/models.dart';
import '../theme.dart';

/// One headline figure, under the words it is always shown with.
///
/// The label is not decoration and it is not optional. A span shown without
/// "upper bound assuming every attempt runs to its timeout" reads as a latency;
/// a fan-out shown without "ceiling with no retry budget or circuit breaker
/// configured" reads as a prediction. Both would be claims this app cannot
/// back, so the label travels with the figure everywhere and there is no way to
/// render one of these without it.
class HeadlineFigure extends StatelessWidget {
  const HeadlineFigure({
    required this.heading,
    required this.value,
    required this.label,
    this.at = '',
    this.footnote = '',
    super.key,
  });

  final String heading;
  final String value;

  /// The words the figure is always shown under.
  final String label;

  /// Where the figure belongs, when it belongs somewhere: the leaf a ceiling
  /// was computed for.
  final String at;

  final String footnote;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: palette.surface,
        border: Border.all(color: palette.border),
        borderRadius: BorderRadius.circular(10),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(heading,
              style: TextStyle(
                  color: palette.mutedText,
                  fontSize: 12,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.4)),
          const SizedBox(height: 4),
          Text(
            value,
            style: figureStyle.copyWith(fontSize: 28, color: palette.onSurface),
          ),
          if (at.isNotEmpty) ...<Widget>[
            const SizedBox(height: 2),
            Text('at $at',
                style: TextStyle(color: palette.mutedText, fontSize: 13)),
          ],
          const SizedBox(height: 6),
          Text(label, style: TextStyle(color: palette.mutedText, fontSize: 13)),
          if (footnote.isNotEmpty) ...<Widget>[
            const SizedBox(height: 4),
            Text(footnote,
                style: TextStyle(color: palette.mutedText, fontSize: 12)),
          ],
        ],
      ),
    );
  }
}

/// One finding, with the line it is on, the rule it came from, and what it does
/// not settle.
class FindingCard extends StatelessWidget {
  const FindingCard({required this.finding, super.key});

  final Finding finding;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final isDeadline = finding.tier == 1;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: <Widget>[
                Text('line ${finding.line}',
                    style: figureStyle.copyWith(color: palette.mutedText)),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    '${finding.tierLabel}  ${finding.ruleCode}',
                    style: TextStyle(
                      color: isDeadline ? palette.invertedText : palette.onSurface,
                      fontWeight: FontWeight.w700,
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 6),
            Text(finding.detail, style: TextStyle(color: palette.onSurface)),
            if (finding.excerpt.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              Container(
                width: double.infinity,
                padding: const EdgeInsets.all(8),
                decoration: BoxDecoration(
                  border: Border.all(color: palette.border),
                  borderRadius: BorderRadius.circular(6),
                ),
                child: Text(finding.excerpt,
                    style: const TextStyle(
                        fontFamily: 'monospace', fontFamilyFallback: <String>['Courier'])),
              ),
            ],
            if (finding.hopPath.isNotEmpty) ...<Widget>[
              const SizedBox(height: 8),
              Text('hop: ${finding.hopPath}',
                  style: TextStyle(color: palette.mutedText, fontSize: 13)),
            ],
            const SizedBox(height: 8),
            Text('rule: ${finding.ruleTitle}',
                style: TextStyle(color: palette.mutedText, fontSize: 13)),
            const SizedBox(height: 4),
            // The half that stops a finding claiming more than it settles. It
            // is never hidden behind a tap.
            Text('leaves open: ${finding.leavesOpen}',
                style: TextStyle(color: palette.mutedText, fontSize: 13)),
          ],
        ),
      ),
    );
  }
}

/// One hop's working, one term per line, indented to its depth in the tree.
class HopWorking extends StatelessWidget {
  const HopWorking({required this.hop, super.key});

  final HopResult hop;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Padding(
      padding: EdgeInsets.only(left: 12.0 * hop.depth, top: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Row(
            children: <Widget>[
              Text(hop.name,
                  style: TextStyle(
                      fontWeight: FontWeight.w700, color: palette.onSurface)),
              const SizedBox(width: 8),
              Text('line ${hop.line}',
                  style: TextStyle(color: palette.mutedText, fontSize: 12)),
              if (hop.hasBudget) ...<Widget>[
                const SizedBox(width: 8),
                Text('budget ${hop.budgetKind} ${hop.budgetPercent}%',
                    style: TextStyle(color: palette.mutedText, fontSize: 12)),
              ],
              if (hop.inverted) ...<Widget>[
                const SizedBox(width: 8),
                Text('caller gives up first',
                    style: TextStyle(
                        color: palette.invertedText,
                        fontSize: 12,
                        fontWeight: FontWeight.w600)),
              ],
            ],
          ),
          for (final term in hop.terms)
            Padding(
              padding: const EdgeInsets.only(left: 12, top: 2),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  SizedBox(
                    width: 170,
                    child: Text(term.label,
                        style:
                            TextStyle(color: palette.mutedText, fontSize: 13)),
                  ),
                  Expanded(
                    child: Text(term.working,
                        style:
                            TextStyle(color: palette.mutedText, fontSize: 13)),
                  ),
                  Text(term.value,
                      style: figureStyle.copyWith(
                          fontSize: 13, color: palette.onSurface)),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
