import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:slate_sdk/slate_sdk.dart';
import 'package:slate_time_tracker/slate_time_tracker.dart';

/// Fake backend: remembers calls and serves a running/not-running timer.
class _FakeTransport implements SlateTransport {
  final calls = <String>[];
  bool running = false;

  @override
  Future<Object?> send(String method, String path, {Object? body}) async {
    calls.add('$method $path');
    if (path.endsWith('/start')) running = true;
    if (path.endsWith('/stop')) running = false;
    if (path.endsWith('/totals')) {
      return {
        'project_key': 'BAG',
        'total_seconds': 5400,
        'scope': 'everyone',
        'by_member': [
          {'user_id': 'u1', 'user_name': 'Alice Example', 'seconds': 3600},
          {'user_id': 'u2', 'user_name': 'Bob Example', 'seconds': 1800},
        ],
        'by_item': {'BAG-1': 5400},
      };
    }
    return {
      'item_key': 'BAG-1',
      'total_seconds': 600,
      'my_seconds': 600,
      'running': running ? {'item_key': 'BAG-1', 'started_at': DateTime.now().toUtc().toIso8601String()} : null,
    };
  }
}

Widget _wrap(Widget child) => MaterialApp(home: Scaffold(body: child));

void main() {
  test('formatDuration', () {
    expect(formatDuration(45), '45s');
    expect(formatDuration(750), '12m 30s');
    expect(formatDuration(7500), '2h 05m');
    expect(formatDuration(-3), '0s');
  });

  test('plugin metadata matches plugin.json and registers cleanly', () {
    const p = TimeTrackerPlugin();
    expect(p.id, 'time-tracker');
    expect(p.version, '0.1.0');
    SlatePluginRegistry().register(p); // throws if the SDK version were incompatible
    final host = SlateContext(workspaceSlug: 'acme', userId: 'u1', role: 'member', transport: _FakeTransport());
    expect(p.projectTabs(host).single.id, 'time');
  });

  testWidgets('timer panel starts and stops through the plugin API', (tester) async {
    final t = _FakeTransport();
    final api = PluginApi(t, 'acme', 'time-tracker');
    const item = SlateItemRef(key: 'BAG-1', projectKey: 'BAG', title: 'Fix oven', status: 'doing');
    await tester.pumpWidget(_wrap(TimerPanel(api: api, item: item, canWrite: true, isAdmin: false)));
    await tester.pump();
    expect(find.text('10m 00s'), findsOneWidget);

    await tester.tap(find.byKey(const Key('tt-start')));
    await tester.pump();
    await tester.pump();
    expect(t.calls, contains('POST /workspaces/acme/plugins/time-tracker/items/BAG-1/start'));
    expect(find.byKey(const Key('tt-stop')), findsOneWidget);

    await tester.tap(find.byKey(const Key('tt-stop')));
    await tester.pump();
    await tester.pump();
    expect(t.calls, contains('POST /workspaces/acme/plugins/time-tracker/items/BAG-1/stop'));
    expect(find.byKey(const Key('tt-start')), findsOneWidget);
  });

  testWidgets('guests see time but no start button; done items cannot start', (tester) async {
    final api = PluginApi(_FakeTransport(), 'acme', 'time-tracker');
    await tester.pumpWidget(_wrap(TimerPanel(
        api: api, item: const SlateItemRef(key: 'BAG-1', projectKey: 'BAG', title: 't', status: 'doing'), canWrite: false, isAdmin: false)));
    await tester.pump();
    expect(find.byKey(const Key('tt-start')), findsNothing);

    await tester.pumpWidget(_wrap(TimerPanel(
        api: api, item: const SlateItemRef(key: 'BAG-2', projectKey: 'BAG', title: 't', status: 'done'), canWrite: true, isAdmin: false)));
    await tester.pump();
    final start = tester.widget<FilledButton>(find.byKey(const Key('tt-start')));
    expect(start.onPressed, isNull);
  });

  testWidgets('project tab shows totals per member', (tester) async {
    final api = PluginApi(_FakeTransport(), 'acme', 'time-tracker');
    await tester.pumpWidget(_wrap(TimeProjectTab(api: api, projectKey: 'BAG', isAdmin: true)));
    await tester.pump();
    expect(find.text('1h 30m'), findsWidgets);
    expect(find.text('Alice Example'), findsOneWidget);
    expect(find.text('Bob Example'), findsOneWidget);
  });
}
