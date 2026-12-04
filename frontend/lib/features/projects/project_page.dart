import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/mountains.dart';
import '../../core/plugins.dart';
import '../../core/widgets.dart';
import '../auth/auth_cubit.dart';
import '../dashboard/overview_view.dart';
import '../inbox/inbox_view.dart';
import '../sprints/sprints_view.dart';
import '../workspace/shell.dart';
import '../workspace/workspace_cubit.dart';
import 'board_page.dart';
import 'create_item_sheet.dart';
import 'data_actions.dart';
import 'goals_view.dart';
import 'list_page.dart';
import 'project_cubit.dart';
import 'project_settings_view.dart';

const projectTabs = <String, (String, IconData)>{
  'board': ('Board', Icons.view_kanban_outlined),
  'list': ('List', Icons.view_list_outlined),
  'sprints': ('Sprints', Icons.timelapse),
  'goals': ('Goals', Icons.flag_outlined),
  'inbox': ('Inbox', Icons.inbox_outlined),
  'overview': ('Overview', Icons.insights_outlined),
  'settings': ('Settings', Icons.tune),
};

class ProjectPage extends StatelessWidget {
  const ProjectPage({super.key, required this.slug, required this.projectKey, required this.tab, this.openCreate = false});
  final bool openCreate; // opened from the C shortcut or the command palette
  final String slug;
  final String projectKey;
  final String tab;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    final myId = '${context.read<AuthCubit>().state.user?['id']}';
    return BlocProvider<ProjectCubit>(
      key: ValueKey('$slug/$projectKey'),
      create: (_) => ProjectCubit(api, slug, projectKey),
      child: BlocBuilder<ProjectCubit, ProjectState>(builder: (context, st) {
        if (st.loading && st.project.isEmpty) return const LoadingView();
        if (st.error != null && st.project.isEmpty) return ErrorView(message: st.error!, onRetry: () => context.read<ProjectCubit>().load());
        final ws = context.watch<WorkspaceCubit>().state;
        final inboxCount = (asInt(st.project['counts'], 'inbox'));
        final tabs = projectTabs.keys.where((t) => t != 'settings' || ws.isAdmin).toList();
        final pTabs = pluginProjectTabs(context, slug, ws);
        final pluginTab = pTabs.where((t) => t.route == tab).firstOrNull;
        final body = pluginTab != null
            ? pluginTab.tab.builder(context, pluginHost(context, slug), projectKey)
            : switch (tab) {
          'list' => ListView2(slug: slug, myId: myId),
          'sprints' => SprintsView(slug: slug, projectKey: projectKey),
          'goals' => GoalsView(slug: slug),
          'inbox' => InboxView(slug: slug, projectKey: projectKey),
          'overview' => OverviewView(slug: slug, projectKey: projectKey),
          'settings' => ProjectSettingsView(slug: slug),
          _ => BoardView(slug: slug, myId: myId),
        };
        Widget tabButton(String route, IconData icon, String label) => Padding(
              padding: const EdgeInsets.symmetric(horizontal: 2),
              child: DecoratedBox(
                decoration: BoxDecoration(
                    border: Border(bottom: BorderSide(color: route == tab ? Theme.of(context).colorScheme.primary : Colors.transparent, width: 3))),
                child: TextButton.icon(
                  style: TextButton.styleFrom(
                    foregroundColor: route == tab ? Theme.of(context).colorScheme.primary : Theme.of(context).colorScheme.onSurfaceVariant,
                    shape: const RoundedRectangleBorder(),
                  ),
                  onPressed: () => context.go('/w/$slug/p/$projectKey/$route'),
                  icon: Icon(icon, size: 18),
                  label: Text(label),
                ),
              ),
            );
        return Column(children: [
          if (openCreate && ws.canWrite)
            _OpenOnce(onOpen: () {
              showCreateItemSheet(context);
              context.go('/w/$slug/p/$projectKey/$tab');
            }),
          Material(
            color: Colors.transparent,
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              PageBanner(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
                leading: const MenuButton(),
                title: '${st.name}  ·  ${st.key}',
                actions: [
                  PopupMenuButton<String>(
                    tooltip: 'Export',
                    icon: const Icon(Icons.file_download_outlined, color: Colors.white),
                    onSelected: (f) => exportProject(context, slug, projectKey, f),
                    itemBuilder: (_) => const [
                      PopupMenuItem(value: 'csv', child: Text('Export CSV (Jira layout)')),
                      PopupMenuItem(value: 'json', child: Text('Export JSON')),
                      PopupMenuItem(value: 'md', child: Text('Export Markdown')),
                    ],
                  ),
                  if (ws.canWrite)
                    FilledButton.icon(
                      onPressed: () => showCreateItemSheet(context),
                      icon: const Icon(Icons.add),
                      label: const Text('New'),
                    ),
                ],
              ),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                padding: const EdgeInsets.symmetric(horizontal: 8),
                child: Row(children: [
                  for (final t in tabs)
                    Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 2),
                      child: DecoratedBox(
                      decoration: BoxDecoration(border: Border(bottom: BorderSide(color: t == tab ? Theme.of(context).colorScheme.primary : Colors.transparent, width: 3))),
                      child: TextButton.icon(
                        style: TextButton.styleFrom(
                          foregroundColor: t == tab ? Theme.of(context).colorScheme.primary : Theme.of(context).colorScheme.onSurfaceVariant,
                          shape: const RoundedRectangleBorder(),
                        ),
                        onPressed: () => context.go('/w/$slug/p/$projectKey/$t'),
                        icon: Icon(projectTabs[t]!.$2, size: 18),
                        label: Text(t == 'inbox' && inboxCount > 0 ? 'Inbox ($inboxCount)' : projectTabs[t]!.$1),
                      ),
                      ),
                    ),
                  for (final pt in pTabs) tabButton(pt.route, pt.tab.icon, pt.tab.label),
                ]),
              ),
              const Divider(),
            ]),
          ),
          Expanded(child: body),
        ]);
      }),
    );
  }
}

int asInt(dynamic m, String k) => m is Map && m[k] is num ? (m[k] as num).toInt() : 0;

/// Runs [onOpen] once, right after the page appears. Draws nothing.
class _OpenOnce extends StatefulWidget {
  const _OpenOnce({required this.onOpen});
  final VoidCallback onOpen;
  @override
  State<_OpenOnce> createState() => _OpenOnceState();
}

class _OpenOnceState extends State<_OpenOnce> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => widget.onOpen());
  }

  @override
  Widget build(BuildContext context) => const SizedBox.shrink();
}
