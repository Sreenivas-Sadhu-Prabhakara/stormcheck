import 'package:flutter/material.dart';

import 'data/api_client.dart';
import 'data/demo_api_client.dart';
import 'data/http_api_client.dart';
import 'screens/check_screen.dart';
import 'screens/defaults_screen.dart';
import 'screens/rule_book_screen.dart';
import 'screens/runs_screen.dart';
import 'theme.dart';

/// Whether this build is the browser demonstration.
///
/// The published page is compiled with `--dart-define=DEMO=true` and runs
/// against [DemoApiClient]; every other build talks to the Go service. The
/// screens above this line are identical either way.
const bool isDemoBuild = bool.fromEnvironment('DEMO');

/// The client this build uses.
ApiClient defaultApiClient() => isDemoBuild ? DemoApiClient() : HttpApiClient();

void main() => runApp(StormcheckApp(client: defaultApiClient()));

/// The app: a chain file, what its numbers add up to, the rule book behind the
/// findings, and a shelf of values to check your own configuration against.
class StormcheckApp extends StatelessWidget {
  const StormcheckApp({required this.client, super.key});

  final ApiClient client;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'stormcheck',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(lightPalette),
      darkTheme: buildTheme(darkPalette),
      builder: (context, child) {
        final palette = Theme.of(context).brightness == Brightness.dark
            ? darkPalette
            : lightPalette;
        return AppTheme(
          palette: palette,
          child: child ?? const SizedBox.shrink(),
        );
      },
      home: HomePage(client: client),
    );
  }
}

/// The four screens, kept alive side by side so switching away from a
/// half-typed chain file does not throw it away.
class HomePage extends StatefulWidget {
  const HomePage({required this.client, super.key});

  final ApiClient client;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  int _tab = 0;

  /// Bumped whenever a rule or a setting is written. The reading screen watches
  /// it and reads again, so a report is never left on screen under a rule book
  /// that has since been edited.
  int _rulesRevision = 0;

  /// Bumped whenever a reading is kept, so the list reloads.
  int _runsRevision = 0;

  @override
  Widget build(BuildContext context) {
    final screens = <Widget>[
      CheckScreen(
        client: widget.client,
        rulesRevision: _rulesRevision,
        onRunSaved: () => setState(() => _runsRevision++),
      ),
      RunsScreen(
        client: widget.client,
        runsRevision: _runsRevision,
      ),
      RuleBookScreen(
        client: widget.client,
        onChanged: () => setState(() => _rulesRevision++),
      ),
      DefaultsScreen(client: widget.client),
    ];

    return Scaffold(
      body: SafeArea(
        child: IndexedStack(index: _tab, children: screens),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const <NavigationDestination>[
          NavigationDestination(
            icon: Icon(Icons.account_tree_outlined),
            selectedIcon: Icon(Icons.account_tree),
            label: 'Read a chain',
          ),
          NavigationDestination(
            icon: Icon(Icons.inventory_2_outlined),
            selectedIcon: Icon(Icons.inventory_2),
            label: 'Kept',
          ),
          NavigationDestination(
            icon: Icon(Icons.rule_outlined),
            selectedIcon: Icon(Icons.rule),
            label: 'Rule book',
          ),
          NavigationDestination(
            icon: Icon(Icons.menu_book_outlined),
            selectedIcon: Icon(Icons.menu_book),
            label: 'Defaults',
          ),
        ],
      ),
    );
  }
}
