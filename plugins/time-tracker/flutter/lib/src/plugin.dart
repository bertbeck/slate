import 'package:flutter/material.dart';
import 'package:slate_sdk/slate_sdk.dart';

import 'project_tab.dart';
import 'timer_panel.dart';

/// Entry point Slate uses to register this plugin (every plugin package
/// exports a top-level `slatePlugin()`).
SlatePlugin slatePlugin() => const TimeTrackerPlugin();

/// The Time Tracker plugin. Its id matches plugin.json and the Go plugin.
class TimeTrackerPlugin extends SlatePlugin {
  /// Creates the plugin.
  const TimeTrackerPlugin();

  @override
  String get id => 'time-tracker';

  @override
  String get name => 'Time Tracker';

  @override
  String get version => '0.1.0';

  @override
  String get sdkVersion => '0.1.0';

  @override
  Widget? buildItemSidePanel(BuildContext context, SlateContext host, SlateItemRef item) => TimerPanel(
        key: ValueKey('time-tracker/${item.key}'),
        api: host.apiFor(id),
        item: item,
        canWrite: host.canWrite,
        isAdmin: host.isAdmin,
      );

  @override
  List<SlateProjectTab> projectTabs(SlateContext host) => [
        SlateProjectTab(
          id: 'time',
          label: 'Time',
          icon: Icons.timer_outlined,
          builder: (context, host, projectKey) =>
              TimeProjectTab(key: ValueKey('time-tracker/$projectKey'), api: host.apiFor(id), projectKey: projectKey, isAdmin: host.isAdmin),
        ),
      ];
}
