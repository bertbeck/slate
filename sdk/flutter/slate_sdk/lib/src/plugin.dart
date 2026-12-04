import 'package:flutter/widgets.dart';

import 'context.dart';

/// Builds a project tab's body.
typedef SlateProjectTabBuilder = Widget Function(BuildContext context, SlateContext host, String projectKey);

/// Builds a full page for a sidebar entry.
typedef SlatePageBuilder = Widget Function(BuildContext context, SlateContext host);

/// A tab a plugin adds to every project ("project.tab" slot).
class SlateProjectTab {
  /// Creates a project tab.
  const SlateProjectTab({required this.id, required this.label, required this.icon, required this.builder});

  /// Unique within the plugin; must match a "project.tab" id in plugin.json.
  final String id;

  /// Tab label.
  final String label;

  /// Tab icon.
  final IconData icon;

  /// Builds the tab body.
  final SlateProjectTabBuilder builder;
}

/// A sidebar entry that opens a plugin page ("sidebar.nav" slot).
class SlateNavEntry {
  /// Creates a sidebar entry.
  const SlateNavEntry({required this.id, required this.label, required this.icon, required this.builder});

  /// Unique within the plugin; must match a "sidebar.nav" id in plugin.json.
  final String id;

  /// Entry label.
  final String label;

  /// Entry icon.
  final IconData icon;

  /// Builds the page.
  final SlatePageBuilder builder;
}

/// Base class for every frontend plugin. Override only the slots you fill;
/// the defaults leave a slot empty.
abstract class SlatePlugin {
  /// Const constructor for subclasses.
  const SlatePlugin();

  /// Must equal "id" in plugin.json and the backend plugin's ID.
  String get id;

  /// Human-readable name.
  String get name;

  /// The plugin's own version.
  String get version;

  /// The SDK version the plugin was built against.
  String get sdkVersion;

  /// "item.side_panel": a section under the item's properties.
  Widget? buildItemSidePanel(BuildContext context, SlateContext host, SlateItemRef item) => null;

  /// "project.tab": tabs added to every project.
  List<SlateProjectTab> projectTabs(SlateContext host) => const [];

  /// "workspace.settings": a section on the workspace settings page.
  Widget? buildWorkspaceSettings(BuildContext context, SlateContext host) => null;

  /// "sidebar.nav": entries in the workspace sidebar.
  List<SlateNavEntry> navEntries(SlateContext host) => const [];
}
