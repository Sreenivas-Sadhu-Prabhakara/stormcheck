import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:stormcheck_app/data/demo_api_client.dart';
import 'package:stormcheck_app/domain/models.dart';
import 'package:stormcheck_app/screens/check_screen.dart';

import '../support/harness.dart';

void main() {
  testWidgets('it reads the chain it opens with and shows all three figures',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    // The example the screen opens with is the worked example, so the three
    // figures are the ones the domain tests work out by hand. Each one appears
    // twice: once as the headline and once in the working under it, which is
    // the point — the figure and the sum that produced it are both on screen.
    expect(
        find.descendant(
            of: find.byKey(const Key('worst-span')), matching: find.text('91.500s')),
        findsOneWidget);
    expect(
        find.descendant(
            of: find.byKey(const Key('leaf-ceiling')), matching: find.text('27.00×')),
        findsOneWidget);
    expect(
        find.descendant(
            of: find.byKey(const Key('budgeted-ceiling')),
            matching: find.text('10.80×')),
        findsOneWidget);
  });

  // The words are not decoration. A span shown without them reads as a latency
  // and a fan-out shown without them reads as a prediction, and this app can
  // back neither.
  testWidgets('every headline figure carries the words it is shown under',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    expect(find.text(Labels.span), findsOneWidget);
    expect(find.text(Labels.ceiling), findsOneWidget);
    expect(find.text(Labels.budgeted), findsOneWidget);
  });

  testWidgets('with no budget declared there is no second figure, and it says why',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('chain-source')),
        'a timeout=30s attempts=3\n  b timeout=1s attempts=3\n');
    await tester.tap(find.byKey(const Key('read-button')));
    await tester.pumpAndSettle();

    expect(find.text(Labels.noBudget), findsOneWidget);
    expect(find.text(Labels.budgeted), findsNothing);
    // An em-dash, not 0.00×: a zero would be a figure nobody computed.
    expect(
        find.descendant(
            of: find.byKey(const Key('budgeted-ceiling')),
            matching: find.text(Labels.unknown)),
        findsOneWidget);
  });

  testWidgets('every finding shows what it does not settle', (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    expect(find.textContaining('leaves open:'), findsWidgets);
    expect(find.textContaining('SC-DEADLINE-INVERTED'), findsOneWidget);
  });

  testWidgets('the working is on screen, term by term', (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    expect(find.text('3 × 8.000s'), findsOneWidget);
    expect(find.text('0.100s + 0.200s'), findsOneWidget);
    expect(find.text('8.000s − 19.650s'), findsOneWidget);
    expect(find.text('-11.650s'), findsOneWidget);
  });

  testWidgets('a clean chain file produces nothing and says so', (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('chain-source')),
        'edge      timeout=20s attempts=2 base=200ms factor=2 jitter=full  budget=envoy:10%\n'
        '  catalog timeout=6s  attempts=2 base=100ms factor=2 jitter=equal budget=grpc:10%\n');
    await tester.tap(find.byKey(const Key('read-button')));
    await tester.pumpAndSettle();

    expect(find.textContaining('Nothing found in 2 hop(s)'), findsOneWidget);
    expect(find.textContaining('leaves open:'), findsNothing);
  });

  testWidgets('an empty file gets a neutral note, not a figure', (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () {},
    )));
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('chain-source')), '# nothing\n');
    await tester.tap(find.byKey(const Key('read-button')));
    await tester.pumpAndSettle();

    expect(find.byKey(const Key('report-note')), findsOneWidget);
    expect(find.textContaining('nothing to add up'), findsOneWidget);
  });

  testWidgets('a reading can be kept, and the sample marker is refused',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 20000));
    var saved = 0;
    await tester.pumpWidget(harness(CheckScreen(
      client: DemoApiClient(),
      rulesRevision: 0,
      onRunSaved: () => saved++,
    )));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byKey(const Key('run-reference')), '${Run.sampleReferencePrefix}MINE');
    await tester.enterText(find.byKey(const Key('run-title')), 'my chain');
    await tester.tap(find.byKey(const Key('save-button')));
    await tester.pumpAndSettle();
    expect(find.textContaining(Run.sampleReferencePrefix), findsWidgets);
    expect(saved, 0);

    await tester.enterText(find.byKey(const Key('run-reference')), 'CHECKOUT-1');
    await tester.tap(find.byKey(const Key('save-button')));
    await tester.pumpAndSettle();
    expect(find.text('Kept as CHECKOUT-1.'), findsOneWidget);
    expect(saved, 1);
  });
}
