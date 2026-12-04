import 'package:flutter_test/flutter_test.dart';
import 'package:slate_sandbox_host/api.dart';
import 'package:slate_sandbox_host/screens.dart';

void main() {
  test('only plugins the server loaded, with declared slots, are shown', () {
    final s = Session(
      api: SandboxApi('sandbox-ava'),
      userId: 'u-ava',
      slug: 'northwind',
      role: 'owner',
      plugins: [
        {
          'id': 'time-tracker',
          'ui': [
            {'slot': 'item.side_panel', 'id': 'timer'},
            {'slot': 'project.tab', 'id': 'time'},
          ],
        },
        {'id': 'not-registered-here', 'ui': []},
      ],
    );
    expect(s.enabled.map((p) => p.id), ['time-tracker']);
    expect(s.declared('time-tracker', 'project.tab', 'time'), isTrue);
    expect(s.declared('time-tracker', 'sidebar.nav'), isFalse);
    expect(s.isAdmin, isTrue);
  });
}
