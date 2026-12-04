/// Slate plugin SDK for Flutter (v0.1.0).
///
/// A frontend plugin extends [SlatePlugin] and fills one or more UI slots:
/// the item detail side panel, a project tab, a workspace settings section or
/// a sidebar navigation entry. Slate shows a slot only when the server reports
/// the plugin as enabled for the workspace.
///
/// Plugins talk to their own backend routes through [PluginApi] and style
/// themselves with [SlateTokens]. Nothing here imports Slate's app code.
library;

export 'src/api.dart';
export 'src/context.dart';
export 'src/plugin.dart';
export 'src/registry.dart';
export 'src/theme.dart';
export 'src/version.dart';
