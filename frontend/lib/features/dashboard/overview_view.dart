import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_markdown/flutter_markdown.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../sprints/sprints_view.dart' show healthColor, healthLabel;

class OverviewView extends StatelessWidget {
  const OverviewView({super.key, required this.slug, required this.projectKey});
  final String slug;
  final String projectKey;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('overview-$slug-$projectKey'),
      create: (_) => LoadCubit<Json>(() async => asJson(await api.get('/workspaces/$slug/projects/$projectKey/overview'))),
      child: BlocBuilder<LoadCubit<Json>, Loaded<Json>>(builder: (context, st) {
        final d = st.data;
        if (d == null) return st.error != null ? ErrorView(message: st.error!) : const LoadingView();
        final cs = Theme.of(context).colorScheme;
        final sprint = d['active_sprint'] == null ? null : asJson(d['active_sprint']);
        final byKind = asJson(d['open_by_kind']);
        final sev = asJson(d['bugs_by_sev']);
        final goals = asItems(d['goals']);
        final debt = asItems(d['debt']);
        final activity = asList(d['activity']);
        return ListView(padding: const EdgeInsets.all(16), children: [
          Text('Overview', style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 12),
          _Summary(slug: slug, projectKey: projectKey, project: asJson(d['project']), onSaved: () => context.read<LoadCubit<Json>>().load(quiet: true)),
          _ActiveWork(slug: slug, work: asJson(d['active_work'])),
          _Section(title: 'Progress', child: ProgressLine(d['progress'] is Map ? asJson(d['progress']) : null)),
          if (sprint != null)
            _Section(
              title: '${sprint['name']}',
              trailing: SmallChip(healthLabel('${sprint['health']}'), color: healthColor('${sprint['health']}')),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                if ('${sprint['goal'] ?? ''}'.isNotEmpty) Text('${sprint['goal']}'),
                const SizedBox(height: 8),
                ProgressLine(asJson(sprint['progress'])),
                Text('${sprint['days_left']} days left', style: Theme.of(context).textTheme.bodySmall),
              ]),
            ),
          _Section(
            title: 'Open work',
            child: Wrap(spacing: 8, runSpacing: 8, children: [
              for (final k in kinds)
                if ((byKind[k] as num? ?? 0) > 0) SmallChip('${kindLabel(k)} ${byKind[k]}', color: kindColor(k), icon: kindIcon(k)),
              if ((d['inbox_count'] as num? ?? 0) > 0) SmallChip('Inbox ${d['inbox_count']}', icon: Icons.inbox_outlined),
              if (byKind.isEmpty) const Text('Nothing open.'),
            ]),
          ),
          if (sev.isNotEmpty)
            _Section(
              title: 'Open bugs by severity',
              child: Wrap(spacing: 8, children: [
                for (final s in ['s1', 's2', 's3', 's4', 'none'])
                  if (sev[s] != null) SmallChip('${s.toUpperCase()}: ${sev[s]}', color: s == 's1' ? Colors.red : s == 's2' ? Colors.orange : null),
              ]),
            ),
          if (goals.isNotEmpty)
            _Section(
              title: 'Goals',
              child: Column(children: [
                for (final g in goals)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 6),
                    child: InkWell(
                      onTap: () => context.go('/w/$slug/i/${g.key}'),
                      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                        Text(g.title, style: const TextStyle(fontWeight: FontWeight.w600)),
                        const SizedBox(height: 4),
                        g.childCount == 0 ? const Text('No child items yet.') : ProgressLine(g.progress),
                      ]),
                    ),
                  ),
              ]),
            ),
          if (debt.isNotEmpty)
            _Section(
              title: 'Debt register (issues and deficiencies)',
              child: Column(children: [
                for (final i in debt)
                  ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    leading: KindChip(i.kind, compact: true),
                    title: Text(i.title, maxLines: 1, overflow: TextOverflow.ellipsis),
                    trailing: PriorityDot(i.priority),
                    onTap: () => context.go('/w/$slug/i/${i.key}'),
                  ),
              ]),
            ),
          _Section(
            title: 'Recent activity',
            child: Column(children: [
              if (activity.isEmpty) const Text('No activity yet.'),
              for (final a in activity)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 3),
                  child: Row(children: [
                    Expanded(child: Text('${a['actor']} ${a['action']} ${a['item_key']}${'${a['field']}'.isEmpty ? '' : ' (${a['field']})'}', style: TextStyle(color: cs.onSurfaceVariant))),
                    Text(ago(a['created_at'] as String?), style: Theme.of(context).textTheme.bodySmall),
                  ]),
                ),
            ]),
          ),
        ]);
      }),
    );
  }
}

class _Section extends StatelessWidget {
  const _Section({required this.title, required this.child, this.trailing});
  final String title;
  final Widget child;
  final Widget? trailing;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(child: Text(title, style: Theme.of(context).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700))),
                if (trailing != null) trailing!,
              ]),
              const SizedBox(height: 10),
              child,
            ]),
          ),
        ),
      );
}

/// Executive summary, repo and README links. Edited in a small dialog.
class _Summary extends StatelessWidget {
  const _Summary({required this.slug, required this.projectKey, required this.project, required this.onSaved});
  final String slug;
  final String projectKey;
  final Json project;
  final VoidCallback onSaved;

  Future<void> _open(String url) => launchUrl(Uri.parse(url), mode: LaunchMode.externalApplication);

  Future<void> _edit(BuildContext context) async {
    final api = context.read<ApiClient>();
    final summary = TextEditingController(text: '${project['description'] ?? ''}');
    final repo = TextEditingController(text: '${project['repo_url'] ?? ''}');
    final readme = TextEditingController(text: '${project['readme_url'] ?? ''}');
    final weekly = TextEditingController(text: '${project['weekly_goal'] ?? ''}');
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Project summary'),
        content: SizedBox(
          width: 520,
          child: SingleChildScrollView(
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              TextField(controller: weekly, maxLength: 300, decoration: const InputDecoration(labelText: "This week's goal", helperText: 'One line. Shows on everyone\'s My work page.')),
              const SizedBox(height: 12),
              TextField(controller: summary, minLines: 4, maxLines: 10, decoration: const InputDecoration(labelText: 'Executive summary', helperText: 'What this is, where it stands, what is next. Markdown works.')),
              const SizedBox(height: 12),
              TextField(controller: repo, decoration: const InputDecoration(labelText: 'GitHub repo', hintText: 'https://github.com/you/project')),
              const SizedBox(height: 12),
              TextField(controller: readme, decoration: const InputDecoration(labelText: 'README link (optional)', helperText: 'Leave empty to use the repo\'s README.md')),
            ]),
          ),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Save')),
        ],
      ),
    );
    if (ok != true || !context.mounted) return;
    await guard(context, () async {
      await api.patch('/workspaces/$slug/projects/$projectKey', {'description': summary.text, 'repo_url': repo.text, 'readme_url': readme.text, 'weekly_goal': weekly.text});
      onSaved();
    });
  }

  @override
  Widget build(BuildContext context) {
    final text = '${project['description'] ?? ''}'.trim();
    final repo = '${project['repo_url'] ?? ''}';
    final readme = '${project['readme_link'] ?? ''}';
    return _Section(
      title: 'Summary',
      trailing: TextButton.icon(onPressed: () => _edit(context), icon: const Icon(Icons.edit_outlined, size: 18), label: const Text('Edit')),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        if ('${project['weekly_goal'] ?? ''}'.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Icon(Icons.flag_outlined, size: 18, color: Theme.of(context).colorScheme.primary),
              const SizedBox(width: 8),
              Expanded(child: Text.rich(TextSpan(children: [
                const TextSpan(text: "This week's goal: ", style: TextStyle(fontWeight: FontWeight.w700)),
                TextSpan(text: '${project['weekly_goal']}'),
              ]))),
            ]),
          ),
        if (text.isEmpty)
          Text('No summary yet. Add a few lines on what this project is and where it stands.', style: TextStyle(color: Theme.of(context).colorScheme.onSurfaceVariant))
        else
          MarkdownBody(data: text, selectable: true, onTapLink: (_, href, __) => href == null ? null : _open(href)),
        const SizedBox(height: 12),
        Wrap(spacing: 8, runSpacing: 8, children: [
          if (repo.isNotEmpty) OutlinedButton.icon(onPressed: () => _open(repo), icon: const Icon(Icons.code, size: 18), label: const Text('GitHub repo')),
          if (readme.isNotEmpty) OutlinedButton.icon(onPressed: () => _open(readme), icon: const Icon(Icons.menu_book_outlined, size: 18), label: const Text('README')),
          if (repo.isEmpty && readme.isEmpty) const Text('No repo linked yet.'),
        ]),
      ]),
    );
  }
}

/// A short list of what is queued, being worked on and waiting for review.
class _ActiveWork extends StatelessWidget {
  const _ActiveWork({required this.slug, required this.work});
  final String slug;
  final Json work;

  @override
  Widget build(BuildContext context) {
    const groups = [('doing', 'Doing'), ('review', 'Review'), ('todo', 'To do')];
    final any = groups.any((g) => asItems(work[g.$1]).isNotEmpty);
    return _Section(
      title: 'In flight',
      child: !any
          ? const Text('Nothing is to do, doing or in review.')
          : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              for (final g in groups)
                if (asItems(work[g.$1]).isNotEmpty) ...[
                  Padding(padding: const EdgeInsets.only(top: 6, bottom: 2), child: Text(g.$2, style: Theme.of(context).textTheme.labelLarge)),
                  for (final i in asItems(work[g.$1]))
                    ListTile(
                      dense: true,
                      contentPadding: EdgeInsets.zero,
                      leading: KindChip(i.kind, compact: true),
                      title: Text('${i.key}  ${i.title}', maxLines: 1, overflow: TextOverflow.ellipsis),
                      subtitle: i.assignee == null ? null : Text(i.assignee!.name),
                      trailing: PriorityDot(i.priority),
                      onTap: () => context.go('/w/$slug/i/${i.key}'),
                    ),
                ],
            ]),
    );
  }
}
