import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/demo_api_client.dart';
import 'package:stormcheck_app/data/reference_seed.dart';
import 'package:stormcheck_app/domain/models.dart';
import 'package:stormcheck_app/screens/defaults_screen.dart';
import 'package:stormcheck_app/widgets/provenance_chip.dart';

import '../support/harness.dart';

void main() {
  testWidgets('every corpus row is on screen with its quote, page and date',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(harness(DefaultsScreen(client: DemoApiClient())));
    await tester.pumpAndSettle();

    for (final row in referenceDefaults) {
      expect(find.byKey(Key('default-${row.code}')), findsOneWidget,
          reason: row.code);
      expect(find.text('"${row.docQuote}"'), findsOneWidget, reason: row.code);
      // findsWidgets, not findsOneWidget: four of the twelve rows are quoted
      // off the same AWS page, and each of them carries it.
      expect(find.text(row.docUrl), findsWidgets, reason: row.code);
      expect(find.text('read on ${row.verifiedOn}'), findsWidgets,
          reason: row.code);
    }
  });

  // The one label every row is shown under. It says "commonly seen" and not
  // "the default", because a default is a property of a version and a file this
  // program cannot see.
  testWidgets('the notice is on the screen and on every row', (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(harness(DefaultsScreen(client: DemoApiClient())));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('defaults-notice')), findsOneWidget);
    expect(find.text(Labels.defaultsNotice),
        findsNWidgets(referenceDefaults.length + 1));
  });

  testWidgets('the screen says the arithmetic never reads any of this',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(harness(DefaultsScreen(client: DemoApiClient())));
    await tester.pumpAndSettle();

    expect(
        find.textContaining(
            'Nothing on this screen is read when a chain file is read'),
        findsOneWidget);
  });

  testWidgets('a row can be corrected, and the mark changes with it',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(harness(DefaultsScreen(client: DemoApiClient())));
    await tester.pumpAndSettle();

    expect(find.text(ProvenanceChip.ownLabel), findsNothing);

    await tester.enterText(
        find.byKey(const Key('default-field-nginx.proxy_connect_timeout')),
        '75s');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();

    expect(find.text(ProvenanceChip.ownLabel), findsOneWidget);
  });

  testWidgets('a row with no value is refused', (tester) async {
    useTallSurface(tester, size: const Size(1200, 20000));
    await tester.pumpWidget(harness(DefaultsScreen(client: DemoApiClient())));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('default-field-nginx.proxy_connect_timeout')), '');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();

    expect(find.text('the value is required'), findsOneWidget);
  });
}
