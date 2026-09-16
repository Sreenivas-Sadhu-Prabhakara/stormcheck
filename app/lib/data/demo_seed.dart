/// The three sample chain files, as the browser demonstration carries them.
///
/// These are the files db/seed/demo.sql stores, and nothing else: the findings
/// are not copied here. The demonstration runs the same checker over them that
/// the product runs, and test/data/seed_parity_test.dart asserts that what it
/// produces is what the SQL stored — a copied list of findings would agree with
/// itself and prove nothing.
///
/// This file is generated along with db/seed/demo.sql. Change the samples in
/// internal/gendemo and run `go run ./internal/gendemo` from the repository root.
library;

/// One made-up chain file and what it is called.
class DemoSample {
  const DemoSample({
    required this.reference,
    required this.title,
    required this.filename,
    required this.runDate,
    required this.source,
  });

  final String reference;
  final String title;
  final String filename;
  final String runDate;
  final String source;
}

/// Every sample the demonstration shows. Each reference starts with the sample
/// marker, so nothing here can be mistaken for somebody's own work.
const List<DemoSample> demoSamples = <DemoSample>[
  DemoSample(
    reference: 'DEMO-0001',
    title: 'Sample: a made-up checkout chain',
    filename: 'checkout.chain',
    runDate: '2026-01-12',
    source: 'gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full\n  checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s jitter=full budget=envoy:20%\n    payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none\n    ledger   timeout=2s  attempts=2 base=50ms  factor=2 cap=1s jitter=full\n',
  ),
  DemoSample(
    reference: 'DEMO-0002',
    title: 'Sample: the same shape with nothing wrong with it',
    filename: 'catalog.chain',
    runDate: '2026-01-12',
    source: 'edge      timeout=20s attempts=2 base=200ms factor=2 jitter=full  budget=envoy:10%\n  catalog timeout=6s  attempts=2 base=100ms factor=2 jitter=equal budget=grpc:10%\n',
  ),
  DemoSample(
    reference: 'DEMO-0003',
    title: 'Sample: a chain file typed out in a hurry',
    filename: 'frontend.chain',
    runDate: '2026-01-13',
    source: 'frontend  timeout=15s attempts=2\n  search  timeout=4s retries=3\n    index timeout=9s attempts=4 base=1s factor=1 cap=500ms jitter=none\n',
  ),
];
