import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:slate_sdk/slate_sdk.dart';
// plugin-imports:begin (scripts/link-plugin.sh edits between these markers)
import 'package:slate_time_tracker/slate_time_tracker.dart' as plugin_time_tracker;
// plugin-imports:end

import '../features/auth/auth_cubit.dart';
import '../features/workspace/workspace_cubit.dart';
import 'api_client.dart';
import 'models.dart';

/// Plugins compiled into this build. A plugin's slots appear only when the
/// server lists it in GET /workspaces/:ws/plugins (the PLUGINS env var).
final SlatePluginRegistry pluginRegistry = SlatePluginRegistry()
  // plugin-registry:begin (scripts/link-plugin.sh edits between these markers)
  ..register(plugin_time_tracker.slatePlugin())
  // plugin-registry:end
  ;

/// Connects the SDK to the app's ApiClient, mapping its errors to SDK errors.
class ApiTransport implements SlateTransport {
  ApiTransport(this.api);
  final ApiClient api;

  @override
  Future<Object?> send(String method, String path, {Object? body}) async {
    try {
      switch (method) {
        case 'GET':
          return await api.get(path);
        case 'POST':
          return await api.post(path, body);
        case 'PUT':
          return await api.put(path, body ?? const <String, dynamic>{});
        case 'PATCH':
          return await api.patch(path, body ?? const <String, dynamic>{});
        case 'DELETE':
          return await api.delete(path);
      }
      throw ArgumentError.value(method, 'method');
    } on ApiException catch (e) {
      throw SlateApiException(e.status, e.code, e.message);
    }
  }
}

/// Enabled plugins for the current workspace, in registration order.
List<SlatePlugin> enabledPlugins(WorkspaceState ws) =>
    pluginRegistry.enabled({for (final p in ws.plugins) '${p['id']}'});

/// Whether the server declared [slot]/[slotId] for [pluginId] in plugin.json.
bool slotDeclared(WorkspaceState ws, String pluginId, String slot, [String? slotId]) {
  for (final p in ws.plugins) {
    if (p['id'] != pluginId) continue;
    for (final u in asList(p['ui'])) {
      if (u['slot'] == slot && (slotId == null || u['id'] == slotId)) return true;
    }
  }
  return false;
}

/// The SDK context for the current user and workspace.
SlateContext pluginHost(BuildContext context, String slug) {
  final ws = context.read<WorkspaceCubit>().state;
  return SlateContext(
    workspaceSlug: slug,
    userId: '${context.read<AuthCubit>().state.user?['id'] ?? ''}',
    role: ws.role,
    transport: ApiTransport(context.read<ApiClient>()),
  );
}

/// A plugin project tab, addressed in the URL as "x.<pluginId>.<tabId>".
class PluginTab {
  PluginTab(this.plugin, this.tab);
  final SlatePlugin plugin;
  final SlateProjectTab tab;
  String get route => 'x.${plugin.id}.${tab.id}';
}

/// Project tabs from enabled plugins.
List<PluginTab> pluginProjectTabs(BuildContext context, String slug, WorkspaceState ws) {
  final host = pluginHost(context, slug);
  return [
    for (final p in enabledPlugins(ws))
      for (final t in p.projectTabs(host))
        if (slotDeclared(ws, p.id, 'project.tab', t.id)) PluginTab(p, t),
  ];
}

/// Item side-panel sections from enabled plugins.
List<Widget> pluginItemPanels(BuildContext context, String slug, WorkspaceState ws, SlateItemRef item) {
  final host = pluginHost(context, slug);
  return [
    for (final p in enabledPlugins(ws))
      if (slotDeclared(ws, p.id, 'item.side_panel'))
        if (p.buildItemSidePanel(context, host, item) case final Widget w) w,
  ];
}

/// Workspace settings sections from enabled plugins: the plugin's own widget
/// (if any) plus a generic editor for its declared settings.
List<Widget> pluginSettingsSections(BuildContext context, String slug, WorkspaceState ws) {
  final host = pluginHost(context, slug);
  final out = <Widget>[];
  for (final p in enabledPlugins(ws)) {
    final info = ws.plugins.firstWhere((j) => j['id'] == p.id, orElse: () => <String, dynamic>{});
    final custom = slotDeclared(ws, p.id, 'workspace.settings') ? p.buildWorkspaceSettings(context, host) : null;
    if (custom != null) out.add(custom);
    if (asList(info['settings']).isNotEmpty) {
      out.add(PluginSettingsCard(key: ValueKey('plugin-settings/${p.id}'), name: p.name, api: host.apiFor(p.id), canEdit: ws.isAdmin));
    }
  }
  return out;
}

/// Sidebar entries from enabled plugins: (plugin, entry).
List<(SlatePlugin, SlateNavEntry)> pluginNavEntries(BuildContext context, String slug, WorkspaceState ws) {
  final host = pluginHost(context, slug);
  return [
    for (final p in enabledPlugins(ws))
      for (final e in p.navEntries(host))
        if (slotDeclared(ws, p.id, 'sidebar.nav', e.id)) (p, e),
  ];
}

/// Full page for a plugin sidebar entry (/w/:ws/x/:plugin/:entry).
class PluginPage extends StatelessWidget {
  const PluginPage({super.key, required this.slug, required this.pluginId, required this.entryId});
  final String slug;
  final String pluginId;
  final String entryId;

  @override
  Widget build(BuildContext context) {
    final ws = context.watch<WorkspaceCubit>().state;
    for (final (p, e) in pluginNavEntries(context, slug, ws)) {
      if (p.id == pluginId && e.id == entryId) {
        return Scaffold(appBar: AppBar(title: Text(e.label)), body: e.builder(context, pluginHost(context, slug)));
      }
    }
    return Scaffold(appBar: AppBar(), body: Center(child: Text(ws.loading ? 'Loading…' : 'This plugin page is not available.')));
  }
}

/// Generic editor for a plugin's declared settings (string, bool, int).
class PluginSettingsCard extends StatefulWidget {
  const PluginSettingsCard({super.key, required this.name, required this.api, required this.canEdit});
  final String name;
  final PluginApi api;
  final bool canEdit;

  @override
  State<PluginSettingsCard> createState() => _PluginSettingsCardState();
}

class _PluginSettingsCardState extends State<PluginSettingsCard> {
  List<Json> _schema = const [];
  Json _values = {};
  String? _error;
  String? _saved;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await widget.api.settings();
      if (!mounted) return;
      setState(() {
        _schema = asList(r['schema']);
        _values = asJson(r['values']);
        _error = null;
      });
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  Future<void> _save(String key, Object value) async {
    try {
      final r = await widget.api.saveSettings({key: value});
      if (!mounted) return;
      setState(() {
        _values = asJson(r['values']);
        _error = null;
        _saved = 'Saved';
      });
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('${widget.name} (plugin)', style: Theme.of(context).textTheme.titleMedium),
            if (!widget.canEdit)
              Text('Only workspace admins can change these.', style: Theme.of(context).textTheme.bodySmall),
            const SizedBox(height: 8),
            for (final f in _schema) _field(f),
            if (_error != null) Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error)),
            if (_saved != null && _error == null) Text(_saved!, style: Theme.of(context).textTheme.bodySmall),
          ]),
        ),
      ),
    );
  }

  Widget _field(Json f) {
    final key = '${f['key']}';
    final label = '${f['label'] ?? key}';
    final v = _values[key];
    switch (f['type']) {
      case 'bool':
        return SwitchListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(label),
          value: v == true,
          onChanged: widget.canEdit ? (b) => _save(key, b) : null,
        );
      case 'int':
        return TextFormField(
          key: ValueKey('$key/$v'),
          initialValue: v == null ? '' : '${(v as num).toInt()}',
          enabled: widget.canEdit,
          keyboardType: TextInputType.number,
          decoration: InputDecoration(labelText: label, helperText: widget.canEdit ? 'Press Enter to save' : null),
          onFieldSubmitted: (s) {
            final n = int.tryParse(s.trim());
            if (n != null) _save(key, n);
          },
        );
      default:
        return TextFormField(
          key: ValueKey('$key/$v'),
          initialValue: v == null ? '' : '$v',
          enabled: widget.canEdit,
          decoration: InputDecoration(labelText: label, helperText: widget.canEdit ? 'Press Enter to save' : null),
          onFieldSubmitted: (s) => _save(key, s.trim()),
        );
    }
  }
}
