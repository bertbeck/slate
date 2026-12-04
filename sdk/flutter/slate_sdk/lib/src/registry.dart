import 'plugin.dart';
import 'version.dart';

final RegExp _idPattern = RegExp(r'^[a-z][a-z0-9-]{1,39}$');

/// The plugins compiled into a Slate build. Slate registers them at start-up
/// and asks for [enabled] ones, using the IDs the server reports for the
/// current workspace.
class SlatePluginRegistry {
  final Map<String, SlatePlugin> _plugins = {};

  /// Adds [plugin]. Throws [ArgumentError] for a bad id, a duplicate id or an
  /// incompatible SDK version, so mistakes show up at start-up.
  void register(SlatePlugin plugin) {
    if (!_idPattern.hasMatch(plugin.id)) {
      throw ArgumentError('plugin id "${plugin.id}" must be 2-40 lowercase letters, digits or dashes');
    }
    if (_plugins.containsKey(plugin.id)) {
      throw ArgumentError('plugin "${plugin.id}" is registered twice');
    }
    final problem = checkSdkCompatible(plugin.sdkVersion);
    if (problem != null) {
      throw ArgumentError('plugin "${plugin.id}": $problem');
    }
    _plugins[plugin.id] = plugin;
  }

  /// Every registered plugin.
  Iterable<SlatePlugin> get all => _plugins.values;

  /// The registered plugin with [id], or null.
  SlatePlugin? byId(String id) => _plugins[id];

  /// Registered plugins whose id is in [enabledIds], in registration order.
  List<SlatePlugin> enabled(Set<String> enabledIds) => [
        for (final p in _plugins.values)
          if (enabledIds.contains(p.id)) p,
      ];
}
