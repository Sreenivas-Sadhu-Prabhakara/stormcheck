import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/demo_api_client.dart';
import 'package:stormcheck_app/domain/models.dart';
import 'package:stormcheck_app/screens/runs_screen.dart';
import 'package:stormcheck_app/widgets/provenance_chip.dart';

import '../support/harness.dart';

void main() {
  testWidgets('it lists the kept readings with what each one said',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('run-DEMO-0001')), findsOneWidget);
    expect(find.byKey(const Key('run-DEMO-0002')), findsOneWidget);
    expect(find.byKey(const Key('run-DEMO-0003')), findsOneWidget);
  });

  // A demonstration whose made-up rows are indistinguishable from real ones is
  // a false claim, whatever the copy underneath says.
  testWidgets('the sample banner stays up while a made-up reading is on screen',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    expect(find.text(SampleDataBanner.message), findsOneWidget);
    expect(find.text('SAMPLE'), findsNWidgets(3));
  });

  testWidgets('opening a reading shows its file and its findings',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('run-DEMO-0001')));
    await tester.pumpAndSettle();

    expect(find.text('91.500s'), findsOneWidget);
    expect(find.text('27.00×'), findsOneWidget);
    expect(find.text('10.80×'), findsOneWidget);
    expect(find.text(Labels.span), findsOneWidget);
    expect(find.text(Labels.ceiling), findsOneWidget);
    expect(find.textContaining('leaves open:'), findsWidgets);
    // The file it was read from is kept with it, so the reading can be
    // re-derived from the bytes it was made from.
    // A SelectableText renders through more than one widget, so this asks only
    // that the file is there, not how many widgets it took to show it.
    expect(find.textContaining('gateway      timeout=30s'), findsWidgets);
  });

  testWidgets('a reading with nothing in it says so', (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(
        harness(RunsScreen(client: DemoApiClient(), runsRevision: 0)));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('run-DEMO-0002')));
    await tester.pumpAndSettle();

    expect(find.text('Nothing was found in this file.'), findsOneWidget);
  });
}
