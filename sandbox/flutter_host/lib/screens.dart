import 'package:flutter/material.dart';
import 'package:slate_sdk/slate_sdk.dart';

import 'api.dart';
import 'plugins.dart';

/// Everything the screens need about the signed-in user and workspace.
class Session {
  Session({required this.api, required this.userId, required this.slug, required this.role, required this.plugins});
  final SandboxApi api;
  final String userId;
  final String slug;
  final String role;

  /// GET /workspaces/:ws/plugins: [{id, name, version, ui, settings}].
  final List<Map<String, dynamic>> plugins;

  String get base => '/workspaces/$slug';
  bool get isAdmin => role == 'owner' || role == 'admin';
  bool get canWrite => role != 'guest';

  SlateContext get host => SlateContext(workspaceSlug: slug, userId: userId, role: role, transport: api);

  /// Enabled plugins (loaded by the server and registered in this app).
  List<SlatePlugin> get enabled => registry.enabled({for (final p in plugins) '${p['id']}'});

  /// Whether [pluginId] declared [slot] (and [slotId]) in plugin.json, as Slate checks.
  bool declared(String pluginId, String slot, [String? slotId]) {
    for (final p in plugins) {
      if (p['id'] != pluginId) continue;
      for (final u in asList(p['ui'])) {
        if (u['slot'] == slot && (slotId == null || u['id'] == slotId)) return true;
      }
    }
    return false;
  }
}

/// Loads the workspace, then shows projects, settings and plugin pages.
class WorkspaceScreen extends StatefulWidget {
  const WorkspaceScreen({super.key, required this.api, required this.userId, required this.slug});
  final SandboxApi api;
  final String userId;
  final String slug;
  @override
  State<WorkspaceScreen> createState() => _WorkspaceScreenState();
}

class _WorkspaceScreenState extends State<WorkspaceScreen> {
  Session? _session;
  String? _error;
  int _page = 0; // 0 projects, 1 settings, 2+ plugin nav entries

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final ws = await widget.api.getMap('/workspaces/${widget.slug}');
      final plugins = await widget.api.getList('/workspaces/${widget.slug}/plugins');
      if (!mounted) return;
      setState(() => _session = Session(api: widget.api, userId: widget.userId, slug: widget.slug, role: '${ws['role']}', plugins: plugins));
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final s = _session;
    if (s == null) {
      return Scaffold(appBar: AppBar(), body: Center(child: _error != null ? Text(_error!) : const CircularProgressIndicator()));
    }
    final nav = [
      for (final p in s.enabled)
        for (final e in p.navEntries(s.host))
          if (s.declared(p.id, 'sidebar.nav', e.id)) e,
    ];
    final pages = <Widget>[
      ProjectsView(session: s),
      SettingsView(session: s),
      for (final e in nav) Builder(builder: (context) => e.builder(context, s.host)),
    ];
    return Scaffold(
      appBar: AppBar(title: Text('${s.slug} · ${s.role}')),
      body: Row(children: [
        NavigationRail(
          selectedIndex: _page,
          onDestinationSelected: (i) => setState(() => _page = i),
          labelType: NavigationRailLabelType.all,
          destinations: [
            const NavigationRailDestination(icon: Icon(Icons.folder_outlined), label: Text('Projects')),
            const NavigationRailDestination(icon: Icon(Icons.tune), label: Text('Settings')),
            for (final e in nav) NavigationRailDestination(icon: Icon(e.icon), label: Text(e.label)),
          ],
        ),
        const VerticalDivider(width: 1),
        Expanded(child: pages[_page]),
      ]),
    );
  }
}

/// Lists the workspace's projects.
class ProjectsView extends StatelessWidget {
  const ProjectsView({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) => FutureBuilder<List<Map<String, dynamic>>>(
        future: session.api.getList('${session.base}/projects'),
        builder: (context, snap) {
          if (snap.hasError) return Center(child: Text('${snap.error}'));
          if (!snap.hasData) return const Center(child: CircularProgressIndicator());
          return ListView(children: [
            for (final p in snap.data!)
              ListTile(
                leading: CircleAvatar(child: Text('${p['key']}'.substring(0, 1))),
                title: Text('${p['name']}'),
                subtitle: Text('${p['key']}${p['private'] == true ? ' · private' : ''}'),
                onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => ProjectScreen(session: session, project: p))),
              ),
          ]);
        },
      );
}

/// A project: an "Items" tab plus every plugin project tab.
class ProjectScreen extends StatelessWidget {
  const ProjectScreen({super.key, required this.session, required this.project});
  final Session session;
  final Map<String, dynamic> project;

  @override
  Widget build(BuildContext context) {
    final key = '${project['key']}';
    final tabs = [
      for (final p in session.enabled)
        for (final t in p.projectTabs(session.host))
          if (session.declared(p.id, 'project.tab', t.id)) t,
    ];
    return DefaultTabController(
      length: 1 + tabs.length,
      child: Scaffold(
        appBar: AppBar(
          title: Text('${project['name']} · $key'),
          bottom: TabBar(isScrollable: true, tabs: [
            const Tab(icon: Icon(Icons.view_list_outlined), text: 'Items'),
            for (final t in tabs) Tab(icon: Icon(t.icon), text: t.label),
          ]),
        ),
        body: TabBarView(children: [
          ItemsList(session: session, projectKey: key),
          for (final t in tabs) Builder(builder: (context) => t.builder(context, session.host, key)),
        ]),
      ),
    );
  }
}

/// The items in a project.
class ItemsList extends StatefulWidget {
  const ItemsList({super.key, required this.session, required this.projectKey});
  final Session session;
  final String projectKey;
  @override
  State<ItemsList> createState() => _ItemsListState();
}

class _ItemsListState extends State<ItemsList> {
  late Future<List<Map<String, dynamic>>> _items = _fetch();

  Future<List<Map<String, dynamic>>> _fetch() => widget.session.api.getList('${widget.session.base}/projects/${widget.projectKey}/items');

  @override
  Widget build(BuildContext context) => FutureBuilder<List<Map<String, dynamic>>>(
        future: _items,
        builder: (context, snap) {
          if (snap.hasError) return Center(child: Text('${snap.error}'));
          if (!snap.hasData) return const Center(child: CircularProgressIndicator());
          return RefreshIndicator(
            onRefresh: () async => setState(() => _items = _fetch()),
            child: ListView(children: [
              for (final it in snap.data!)
                ListTile(
                  leading: Text('${it['key']}', style: const TextStyle(fontWeight: FontWeight.w600)),
                  title: Text('${it['title']}'),
                  subtitle: Text('${it['kind']} · ${it['status']}${it['parent_key'] != null && it['parent_key'] != '' ? ' · in ${it['parent_key']}' : ''}'),
                  trailing: Text('${asMap(it['assignee'])['name'] ?? ''}'),
                  onTap: () async {
                    await Navigator.of(context).push(MaterialPageRoute(builder: (_) => ItemScreen(session: widget.session, itemKey: '${it['key']}')));
                    if (mounted) setState(() => _items = _fetch());
                  },
                ),
            ]),
          );
        },
      );
}

/// An item with its status, comments and every plugin side-panel section.
class ItemScreen extends StatefulWidget {
  const ItemScreen({super.key, required this.session, required this.itemKey});
  final Session session;
  final String itemKey;
  @override
  State<ItemScreen> createState() => _ItemScreenState();
}

class _ItemScreenState extends State<ItemScreen> {
  Map<String, dynamic>? _item;
  String? _error;
  final _comment = TextEditingController();

  String get _path => '${widget.session.base}/items/${widget.itemKey}';

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _comment.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final r = await widget.session.api.getMap(_path);
      if (mounted) setState(() => _item = asMap(r['item']));
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  Future<void> _run(Future<Object?> Function() action) async {
    try {
      await action();
      await _load();
    } on SlateApiException catch (e) {
      if (mounted) ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(e.message)));
    }
  }

  @override
  Widget build(BuildContext context) {
    final it = _item;
    if (it == null) {
      return Scaffold(appBar: AppBar(), body: Center(child: _error != null ? Text(_error!) : const CircularProgressIndicator()));
    }
    final s = widget.session;
    final ref = SlateItemRef(key: '${it['key']}', projectKey: '${it['project_key']}', title: '${it['title']}', status: '${it['status']}');
    final panels = <Widget>[
      for (final p in s.enabled)
        if (s.declared(p.id, 'item.side_panel'))
          if (p.buildItemSidePanel(context, s.host, ref) case final Widget w) w,
    ];
    final main = ListView(padding: const EdgeInsets.all(24), children: [
      Text('${it['title']}', style: Theme.of(context).textTheme.headlineSmall),
      const SizedBox(height: 8),
      Wrap(spacing: 8, crossAxisAlignment: WrapCrossAlignment.center, children: [
        Chip(label: Text('${it['kind']}')),
        DropdownButton<String>(
          value: '${it['status']}',
          items: [for (final st in const ['backlog', 'todo', 'doing', 'review', 'done']) DropdownMenuItem(value: st, child: Text(st))],
          // Changing status fires item.updated and item.status_changed to plugins.
          onChanged: s.canWrite ? (v) => _run(() => s.api.send('PATCH', _path, body: {'status': v})) : null,
        ),
        if (asMap(it['assignee'])['name'] != null) Chip(avatar: const Icon(Icons.person, size: 16), label: Text('${asMap(it['assignee'])['name']}')),
      ]),
      const SizedBox(height: 12),
      Text('${it['description'] ?? ''}'),
      const Divider(height: 32),
      Text('Comments', style: Theme.of(context).textTheme.titleMedium),
      for (final c in asList(it['comments']))
        ListTile(dense: true, title: Text('${c['body']}'), subtitle: Text('${asMap(c['author'])['name']}')),
      TextField(
        controller: _comment,
        decoration: const InputDecoration(hintText: 'Add a comment (fires comment.created)'),
        onSubmitted: (v) {
          if (v.trim().isEmpty) return;
          _comment.clear();
          _run(() => s.api.send('POST', '$_path/comments', body: {'body': v.trim()}));
        },
      ),
    ]);
    final side = ListView(padding: const EdgeInsets.all(16), children: [
      Text('Plugin side panel', style: TextStyle(color: SlateTokens.muted(context), fontSize: 12)),
      if (panels.isEmpty) const Text('No plugin fills this slot.'),
      for (final w in panels) ...[w, const Divider(height: 24)],
    ]);
    return Scaffold(
      appBar: AppBar(title: Text('${it['key']}')),
      body: LayoutBuilder(
        builder: (context, c) => c.maxWidth > 800
            ? Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Expanded(child: main),
                const VerticalDivider(width: 1),
                SizedBox(width: 340, child: side),
              ])
            : Column(children: [SizedBox(height: 320, child: side), const Divider(height: 1), Expanded(child: main)]),
      ),
    );
  }
}

/// Workspace settings: each plugin's own section plus its declared settings.
class SettingsView extends StatelessWidget {
  const SettingsView({super.key, required this.session});
  final Session session;

  @override
  Widget build(BuildContext context) {
    final s = session;
    final children = <Widget>[];
    for (final p in s.enabled) {
      final custom = s.declared(p.id, 'workspace.settings') ? p.buildWorkspaceSettings(context, s.host) : null;
      if (custom != null) children.add(custom);
      children.add(_PluginSettings(api: s.host.apiFor(p.id), name: p.name, canEdit: s.isAdmin));
    }
    if (children.isEmpty) children.add(const Text('No plugins are loaded on the staging server.'));
    return ListView(padding: const EdgeInsets.all(16), children: children);
  }
}

class _PluginSettings extends StatefulWidget {
  const _PluginSettings({required this.api, required this.name, required this.canEdit});
  final PluginApi api;
  final String name;
  final bool canEdit;
  @override
  State<_PluginSettings> createState() => _PluginSettingsState();
}

class _PluginSettingsState extends State<_PluginSettings> {
  Map<String, dynamic> _data = const {};
  String? _msg;

  @override
  void initState() {
    super.initState();
    widget.api.settings().then((d) {
      if (mounted) setState(() => _data = d);
    }, onError: (Object e) {
      if (mounted) setState(() => _msg = '$e');
    });
  }

  Future<void> _save(String key, Object value) async {
    try {
      final d = await widget.api.saveSettings({key: value});
      if (mounted) {
        setState(() {
          _data = d;
          _msg = 'Saved';
        });
      }
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _msg = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final values = asMap(_data['values']);
    final schema = asList(_data['schema']);
    if (schema.isEmpty && _msg == null) return const SizedBox.shrink();
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('${widget.name} settings', style: Theme.of(context).textTheme.titleMedium),
          if (!widget.canEdit) const Text('Only workspace admins can change these.'),
          for (final f in schema)
            f['type'] == 'bool'
                ? SwitchListTile(
                    title: Text('${f['label']}'),
                    value: values[f['key']] == true,
                    onChanged: widget.canEdit ? (b) => _save('${f['key']}', b) : null,
                  )
                : TextFormField(
                    key: ValueKey('${f['key']}/${values[f['key']]}'),
                    initialValue: '${values[f['key']] ?? ''}',
                    enabled: widget.canEdit,
                    decoration: InputDecoration(labelText: '${f['label']}', helperText: 'Press Enter to save'),
                    onFieldSubmitted: (v) => _save('${f['key']}', f['type'] == 'int' ? (int.tryParse(v) ?? 0) : v),
                  ),
          if (_msg != null) Padding(padding: const EdgeInsets.only(top: 8), child: Text(_msg!)),
        ]),
      ),
    );
  }
}
