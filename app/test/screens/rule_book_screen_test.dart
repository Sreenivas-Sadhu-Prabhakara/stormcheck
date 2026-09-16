import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/demo_api_client.dart';
import 'package:stormcheck_app/data/reference_seed.dart';
import 'package:stormcheck_app/domain/analyse.dart';
import 'package:stormcheck_app/screens/rule_book_screen.dart';
import 'package:stormcheck_app/widgets/provenance_chip.dart';

import '../support/harness.dart';

void main() {
  testWidgets('every rule is on screen with what it leaves open',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(
        harness(RuleBookScreen(client: DemoApiClient(), onChanged: () {})));
    await tester.pumpAndSettle();

    for (final code in RuleCodes.all) {
      expect(find.byKey(Key('rule-$code')), findsOneWidget, reason: code);
    }
    expect(find.textContaining('leaves open:'),
        findsNWidgets(referenceRules.length));
  });

  // A shipped row is a starting point, not a decision. Showing one beside an
  // edited one with no way to tell them apart would let a default be read as a
  // judgment somebody made.
  testWidgets('a shipped rule is marked as one, and an edit changes the mark',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(
        harness(RuleBookScreen(client: DemoApiClient(), onChanged: () {})));
    await tester.pumpAndSettle();

    expect(find.text(ProvenanceChip.defaultLabel), findsWidgets);
    expect(find.text(ProvenanceChip.ownLabel), findsNothing);

    await tester.tap(find.byKey(Key('rule-switch-${RuleCodes.noJitter}')));
    await tester.pumpAndSettle();

    expect(find.text(ProvenanceChip.ownLabel), findsOneWidget);
  });

  testWidgets('retiring a rule is reported back to the app', (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    var changed = 0;
    await tester.pumpWidget(harness(
        RuleBookScreen(client: DemoApiClient(), onChanged: () => changed++)));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(Key('rule-switch-${RuleCodes.noJitter}')));
    await tester.pumpAndSettle();
    expect(changed, 1);
  });

  testWidgets('the settings are on screen, labelled as uncited defaults',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(
        harness(RuleBookScreen(client: DemoApiClient(), onChanged: () {})));
    await tester.pumpAndSettle();

    for (final setting in referenceSettings) {
      expect(find.byKey(Key('setting-${setting.key}')), findsOneWidget,
          reason: setting.key);
    }
    expect(find.text(ProvenanceChip.defaultExplanation), findsWidgets);
  });

  testWidgets('a setting outside its bounds is refused, with the reason',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(
        harness(RuleBookScreen(client: DemoApiClient(), onChanged: () {})));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('setting-field-fanout_flag_basis_points')), '5000');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();

    expect(find.textContaining('would report every hop'), findsOneWidget);
  });
}
