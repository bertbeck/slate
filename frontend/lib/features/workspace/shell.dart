import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/plugins.dart';
import '../../core/api_client.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../../core/theme_mode.dart';
import '../auth/auth_cubit.dart';
import 'workspace_cubit.dart';

/// Provides the WorkspaceCubit for /w/:ws/** and draws the app chrome.
class WorkspaceShell extends StatelessWidget {
  const WorkspaceShell({super.key, required this.slug, required this.child});
  final String slug;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    return BlocProvider<WorkspaceCubit>(
      key: ValueKey(slug),
      create: (c) => WorkspaceCubit(c.read<ApiClient>(), slug),
      child: BlocBuilder<WorkspaceCubit, WorkspaceState>(
        builder: (context, ws) {
          if (ws.loading && ws.workspace.isEmpty) return const Scaffold(body: LoadingView());
          if (ws.error != null && ws.workspace.isEmpty) {
            return Scaffold(
              body: ErrorView(message: ws.error!, onRetry: () => context.go('/')),
            );
          }
          return CallbackShortcuts(
            bindings: {
              const SingleActivator(LogicalKeyboardKey.keyK, meta: true): () => showCommandPalette(context, slug, ws),
              const SingleActivator(LogicalKeyboardKey.keyK, control: true): () => showCommandPalette(context, slug, ws),
            },
            child: Focus(autofocus: true, onKeyEvent: (node, e) => _plainKey(context, e, slug, ws), child: _Chrome(slug: slug, ws: ws, child: child)),
          );
        },
      ),
    );
  }
}

/// Single-key shortcuts: `/` opens search and `C` starts a new item. They stay out of the way
/// while you are typing in a field or holding a modifier key.
KeyEventResult _plainKey(BuildContext context, KeyEvent e, String slug, WorkspaceState ws) {
  if (e is! KeyDownEvent) return KeyEventResult.ignored;
  final hk = HardwareKeyboard.instance;
  if (hk.isMetaPressed || hk.isControlPressed || hk.isAltPressed) return KeyEventResult.ignored;
  final f = FocusManager.instance.primaryFocus;
  if (f?.context?.widget is EditableText || f?.context?.findAncestorWidgetOfExactType<EditableText>() != null) return KeyEventResult.ignored;
  if (e.logicalKey == LogicalKeyboardKey.slash) {
    context.go('/w/$slug/search');
    return KeyEventResult.handled;
  }
  if (e.logicalKey == LogicalKeyboardKey.keyC && ws.canWrite) {
    final m = RegExp(r'^/w/[^/]+/p/([^/]+)').firstMatch(GoRouterState.of(context).uri.path);
    final key = m?.group(1) ?? (ws.projects.length == 1 ? '${ws.projects.first['key']}' : null);
    if (key != null) {
      context.go('/w/$slug/p/$key/board?new=1');
    } else {
      showCommandPalette(context, slug, ws, initialQuery: 'New item');
    }
    return KeyEventResult.handled;
  }
  return KeyEventResult.ignored;
}

class _Chrome extends StatelessWidget {
  const _Chrome({required this.slug, required this.ws, required this.child});
  final String slug;
  final WorkspaceState ws;
  final Widget child;

  static const _wide = 900.0;

  @override
  Widget build(BuildContext context) {
    final wide = MediaQuery.of(context).size.width >= _wide;
    if (wide) {
      return Scaffold(
        body: Row(children: [
          SizedBox(width: 248, child: _Sidebar(slug: slug, ws: ws)),
          const VerticalDivider(width: 1),
          Expanded(child: child),
        ]),
      );
    }
    final loc = GoRouterState.of(context).uri.path;
    final tabs = ['/w/$slug', '/w/$slug/projects', '/w/$slug/search', '/w/$slug/notifications'];
    var index = 0;
    for (var i = tabs.length - 1; i >= 0; i--) {
      if (loc == tabs[i] || (i > 0 && loc.startsWith(tabs[i]))) {
        index = i;
        break;
      }
    }
    if (loc.contains('/p/')) index = 1;
    return Scaffold(
      drawer: Drawer(child: SafeArea(child: _Sidebar(slug: slug, ws: ws, inDrawer: true))),
      body: SafeArea(bottom: false, child: child),
      bottomNavigationBar: NavigationBar(
        selectedIndex: index,
        onDestinationSelected: (i) => context.go(tabs[i]),
        destinations: [
          const NavigationDestination(icon: Icon(Icons.inbox_outlined), selectedIcon: Icon(Icons.inbox), label: 'My Work'),
          const NavigationDestination(icon: Icon(Icons.folder_outlined), selectedIcon: Icon(Icons.folder), label: 'Projects'),
          const NavigationDestination(icon: Icon(Icons.search), label: 'Search'),
          NavigationDestination(
            icon: Badge(isLabelVisible: ws.unread > 0, label: Text('${ws.unread}'), child: const Icon(Icons.notifications_outlined)),
            label: 'Alerts',
          ),
        ],
      ),
    );
  }
}

/// Button that opens the drawer on narrow screens (used in page app bars).
class MenuButton extends StatelessWidget {
  const MenuButton({super.key});
  @override
  Widget build(BuildContext context) {
    if (MediaQuery.of(context).size.width >= _Chrome._wide) return const SizedBox.shrink();
    return IconButton(icon: const Icon(Icons.menu), onPressed: () {
          // The drawer lives on the shell's Scaffold, not the page's own.
          ScaffoldState? s = Scaffold.maybeOf(context);
          while (s != null && !s.hasDrawer) {
            s = s.context.findAncestorStateOfType<ScaffoldState>();
          }
          s?.openDrawer();
        });
  }
}

class _Sidebar extends StatelessWidget {
  const _Sidebar({required this.slug, required this.ws, this.inDrawer = false});
  final String slug;
  final WorkspaceState ws;
  final bool inDrawer;

  void _go(BuildContext context, String path) {
    if (inDrawer) Navigator.of(context).pop();
    context.go(path);
  }

  @override
  Widget build(BuildContext context) {
    final loc = GoRouterState.of(context).uri.path;
    final auth = context.watch<AuthCubit>().state;

    Widget item(IconData icon, String label, String path, {Widget? trailing, bool exact = false}) {
      final selected = exact ? loc == path : loc == path || loc.startsWith('$path/');
      return ListTile(
        dense: true,
        visualDensity: VisualDensity.compact,
        leading: Icon(icon, size: 20),
        title: Text(label),
        trailing: trailing,
        selected: selected,
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
        contentPadding: const EdgeInsets.symmetric(horizontal: 10),
        onTap: () => _go(context, path),
      );
    }

    Widget section(String text) => Padding(
          padding: const EdgeInsets.fromLTRB(10, 16, 10, 4),
          child: Text(text, style: const TextStyle(fontSize: 11, fontWeight: FontWeight.w700, letterSpacing: 0.9, color: _kSideMuted)),
        );

    // The sidebar is dusk-purple with light text, whatever the page theme is.
    final t = Theme.of(context);
    final side = t.copyWith(
      listTileTheme: ListTileThemeData(
        textColor: _kSideText,
        iconColor: _kSideMuted,
        selectedColor: Colors.white,
        selectedTileColor: Colors.white.withValues(alpha: 0.14),
      ),
      dividerTheme: const DividerThemeData(color: Color(0x22FFFFFF), space: 1),
      iconButtonTheme: IconButtonThemeData(style: IconButton.styleFrom(foregroundColor: Colors.white)),
      popupMenuTheme: const PopupMenuThemeData(color: Colors.white, textStyle: TextStyle(color: Color(0xFF24223A), fontSize: 14)),
    );

    return Theme(
      data: side,
      child: Container(
        color: _kDusk,
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 14, 12, 4),
            child: PopupMenuButton<String>(
              tooltip: 'Switch workspace',
              onSelected: (v) {
                if (v == '+new') {
                  _go(context, '/new-workspace');
                } else {
                  _go(context, '/w/$v');
                }
              },
              itemBuilder: (_) => [
                for (final w in auth.workspaces) PopupMenuItem(value: '${w['slug']}', child: Text('${w['name']}')),
                const PopupMenuDivider(),
                const PopupMenuItem(value: '+new', child: Text('New workspace…')),
              ],
              child: Row(children: [
                Container(
                  width: 30,
                  height: 30,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(color: const Color(0xFF5F609D), borderRadius: BorderRadius.circular(8)),
                  child: Text(ws.name.isEmpty ? 'S' : ws.name[0].toUpperCase(), style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w800)),
                ),
                const SizedBox(width: 10),
                Expanded(child: Text(ws.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w700, color: Colors.white))),
                const Icon(Icons.unfold_more, size: 18, color: _kSideMuted),
              ]),
            ),
          ),
          Expanded(
            child: ListView(padding: const EdgeInsets.symmetric(horizontal: 8), children: [
              section('WORK'),
              item(Icons.inbox_outlined, 'My Work', '/w/$slug', exact: true),
              item(Icons.dashboard_outlined, 'Dashboard', '/w/$slug/dashboard'),
              item(Icons.timelapse, 'Sprints', '/w/$slug/sprints'),
              item(Icons.calendar_month_outlined, 'Calendar', '/w/$slug/calendar'),
              section('FIND'),
              item(Icons.search, 'Search', '/w/$slug/search'),
              item(Icons.notifications_outlined, 'Notifications', '/w/$slug/notifications',
                  trailing: ws.unread > 0
                      ? Container(
                          padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 1),
                          decoration: BoxDecoration(color: const Color(0xFFF2B48C), borderRadius: BorderRadius.circular(10)),
                          child: Text('${ws.unread}', style: const TextStyle(color: _kDusk, fontSize: 11, fontWeight: FontWeight.w800)),
                        )
                      : null),
              if (pluginNavEntries(context, slug, ws).isNotEmpty) ...[
                section('PLUGINS'),
                for (final (p, e) in pluginNavEntries(context, slug, ws)) item(e.icon, e.label, '/w/$slug/x/${p.id}/${e.id}'),
              ],
              section('PROJECTS'),
              for (final p in ws.projects)
                ListTile(
                  dense: true,
                  visualDensity: VisualDensity.compact,
                  leading: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 3),
                    child: Container(width: 10, height: 10, decoration: BoxDecoration(color: _hex(p['color']), shape: BoxShape.circle)),
                  ),
                  title: Text('${p['name']}', maxLines: 1, overflow: TextOverflow.ellipsis),
                  trailing: Text('${p['key']}', style: const TextStyle(fontSize: 11, color: _kSideMuted)),
                  selected: loc.startsWith('/w/$slug/p/${p['key']}'),
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(10)),
                  contentPadding: const EdgeInsets.symmetric(horizontal: 10),
                  onTap: () => _go(context, '/w/$slug/p/${p['key']}/board'),
                ),
              item(Icons.folder_open_outlined, 'All projects', '/w/$slug/projects', exact: true),
              section('WORKSPACE'),
              item(Icons.group_outlined, 'People', '/w/$slug/people'),
              item(Icons.settings_outlined, 'Settings', '/w/$slug/settings'),
            ]),
          ),
          SizedBox(
            height: 92,
            child: Stack(children: [
              const Positioned(left: 0, right: 0, bottom: 0, child: RidgeFooter(height: 92)),
              Align(
                alignment: Alignment.bottomCenter,
                child: ListTile(
                  dense: true,
                  leading: CircleAvatar(radius: 14, backgroundColor: Colors.white, foregroundColor: _kDusk, child: Text(auth.name.isEmpty ? '?' : auth.name[0].toUpperCase())),
                  title: Text(auth.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w600)),
                  subtitle: Text(auth.email, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(color: Color(0xFFC4C1E6), fontSize: 11)),
                  trailing: IconButton(
                    tooltip: 'Sign out',
                    icon: const Icon(Icons.logout, size: 18),
                    onPressed: () => context.read<AuthCubit>().signOut(),
                  ),
                ),
              ),
            ]),
          ),
        ]),
      ),
    );
  }
}

const _kDusk = Color(0xFF2A2656);
const _kSideText = Color(0xFFD9D6F0);
const _kSideMuted = Color(0xFF9C99C8);

Color _hex(dynamic v) {
  final s = '${v ?? ''}'.replaceAll('#', '');
  final n = int.tryParse(s.length == 6 ? 'FF$s' : s, radix: 16);
  return n == null ? const Color(0xFF4F46E5) : Color(n);
}

Color hexColor(dynamic v) => _hex(v);


/// Cmd/Ctrl+K: jump anywhere, or run a command.
Future<void> showCommandPalette(BuildContext context, String slug, WorkspaceState ws, {String initialQuery = ''}) {
  final router = GoRouter.of(context);
  final auth = context.read<AuthCubit>().state;
  final commands = <(String, IconData, VoidCallback)>[
    ('My Work', Icons.inbox_outlined, () => router.go('/w/$slug')),
    ('Dashboard', Icons.dashboard_outlined, () => router.go('/w/$slug/dashboard')),
    ('Sprints', Icons.timelapse, () => router.go('/w/$slug/sprints')),
    ('Calendar', Icons.calendar_month_outlined, () => router.go('/w/$slug/calendar')),
    ('Search', Icons.search, () => router.go('/w/$slug/search')),
    ('Notifications', Icons.notifications_outlined, () => router.go('/w/$slug/notifications')),
    ('All projects', Icons.folder_open_outlined, () => router.go('/w/$slug/projects')),
    ('People', Icons.group_outlined, () => router.go('/w/$slug/people')),
    ('Settings', Icons.settings_outlined, () => router.go('/w/$slug/settings')),
    if (ws.canWrite)
      for (final p in ws.projects) ('New item in ${p['name']}', Icons.add_circle_outline, () => router.go('/w/$slug/p/${p['key']}/board?new=1')),
    for (final p in ws.projects) ...[
      ('Go to ${p['name']} — board', Icons.view_kanban_outlined, () => router.go('/w/$slug/p/${p['key']}/board')),
      ('Start or close a sprint — ${p['name']}', Icons.timelapse, () => router.go('/w/$slug/p/${p['key']}/sprints')),
      ('Go to ${p['name']} — inbox', Icons.inbox_outlined, () => router.go('/w/$slug/p/${p['key']}/inbox')),
    ],
    for (final w in auth.workspaces)
      if ('${w['slug']}' != slug) ('Switch workspace: ${w['name']}', Icons.swap_horiz, () => router.go('/w/${w['slug']}')),
    ('Toggle dark / light theme', Icons.contrast, () => toggleTheme(context)),
  ];
  return showDialog<void>(
    context: context,
    builder: (ctx) => _Palette(
      commands: commands,
      initialQuery: initialQuery,
      onPick: (act) {
        Navigator.of(ctx).pop();
        act();
      },
    ),
  );
}

class _Palette extends StatefulWidget {
  const _Palette({required this.commands, required this.onPick, this.initialQuery = ''});
  final List<(String, IconData, VoidCallback)> commands;
  final ValueChanged<VoidCallback> onPick;
  final String initialQuery;
  @override
  State<_Palette> createState() => _PaletteState();
}

class _PaletteState extends State<_Palette> {
  late String _q = widget.initialQuery;
  late final _ctl = TextEditingController(text: widget.initialQuery);

  @override
  void dispose() {
    _ctl.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final shown = widget.commands.where((c) => c.$1.toLowerCase().contains(_q.toLowerCase())).take(8).toList();
    return Dialog(
      alignment: Alignment.topCenter,
      insetPadding: const EdgeInsets.only(top: 80, left: 16, right: 16),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 520),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Padding(
            padding: const EdgeInsets.all(12),
            child: TextField(
              autofocus: true,
              controller: _ctl,
              decoration: const InputDecoration(hintText: 'Go to… or run a command', prefixIcon: Icon(Icons.keyboard_command_key)),
              onChanged: (v) => setState(() => _q = v),
              onSubmitted: (_) {
                if (shown.isNotEmpty) widget.onPick(shown.first.$3);
              },
            ),
          ),
          for (final c in shown)
            ListTile(dense: true, leading: Icon(c.$2, size: 20), title: Text(c.$1), onTap: () => widget.onPick(c.$3)),
          const SizedBox(height: 8),
        ]),
      ),
    );
  }
}
