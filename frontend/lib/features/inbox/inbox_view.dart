import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../projects/project_cubit.dart';
import '../workspace/workspace_cubit.dart';

/// Suggestions and issues waiting for a decision.
class InboxView extends StatelessWidget {
  const InboxView({super.key, required this.slug, required this.projectKey});
  final String slug;
  final String projectKey;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('inbox-$slug-$projectKey'),
      create: (_) => LoadCubit<List<Item>>(() async {
        final r = asJson(await api.get('/workspaces/$slug/projects/$projectKey/items',
            query: {'triage': 'open', 'page_size': 200, 'sort': 'votes'}));
        return asItems(r['data']);
      }),
      child: _InboxBody(slug: slug),
    );
  }
}

class _InboxBody extends StatelessWidget {
  const _InboxBody({required this.slug});
  final String slug;

  Future<void> _triage(BuildContext context, Item it, String action, {String? kind}) async {
    String? reason;
    if (action == 'decline') {
      final c = TextEditingController();
      final ok = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('Decline'),
          content: TextField(controller: c, autofocus: true, decoration: const InputDecoration(labelText: 'Why? The person who raised it will see this.')),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Decline')),
          ],
        ),
      );
      if (ok != true) return;
      reason = c.text;
    }
    if (!context.mounted) return;
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<List<Item>>>();
    final pc = context.read<ProjectCubit>();
    await guard(context, () async {
      await api.post('/workspaces/$slug/items/${it.key}/triage', {'action': action, if (kind != null) 'kind': kind, if (reason != null) 'reason': reason});
      await load.load(quiet: true);
      await pc.load(quiet: true);
    });
  }

  @override
  Widget build(BuildContext context) {
    final canWrite = context.watch<WorkspaceCubit>().state.canWrite;
    final api = context.read<ApiClient>();
    return BlocBuilder<LoadCubit<List<Item>>, Loaded<List<Item>>>(builder: (context, st) {
      final items = st.data;
      if (items == null) return st.error != null ? ErrorView(message: st.error!) : const LoadingView();
      if (items.isEmpty) {
        return const EmptyView(icon: Icons.inbox_outlined, text: 'Inbox zero. Suggestions and issues from your team and the public form land here.');
      }
      return ListView(padding: const EdgeInsets.all(16), children: [
        Text('Inbox', style: Theme.of(context).textTheme.titleLarge),
        const SizedBox(height: 12),
        for (final it in items)
          Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  InkWell(
                    onTap: () => context.go('/w/$slug/i/${it.key}'),
                    child: Row(children: [
                      KindChip(it.kind),
                      const SizedBox(width: 10),
                      Expanded(child: Text(it.title, style: const TextStyle(fontWeight: FontWeight.w600))),
                      if (it.triage == 'later') const SmallChip('Later'),
                      if (it.source == 'form') const Padding(padding: EdgeInsets.only(left: 6), child: SmallChip('Form', icon: Icons.public)),
                    ]),
                  ),
                  if (it.description.isNotEmpty)
                    Padding(padding: const EdgeInsets.only(top: 6), child: Text(it.description, maxLines: 3, overflow: TextOverflow.ellipsis)),
                  const SizedBox(height: 8),
                  Wrap(spacing: 8, runSpacing: 4, crossAxisAlignment: WrapCrossAlignment.center, children: [
                    OutlinedButton.icon(
                      icon: const Icon(Icons.thumb_up_alt_outlined, size: 16),
                      label: Text('${it.votes}'),
                      onPressed: () => guard(context, () async {
                        final load = context.read<LoadCubit<List<Item>>>();
                        await api.post('/workspaces/$slug/items/${it.key}/vote');
                        await load.load(quiet: true);
                      }),
                    ),
                    Text('${ago(it.j['created_at'] as String?)}${it.reporter != null ? ' · ${it.reporter!.name}' : ''}',
                        style: Theme.of(context).textTheme.bodySmall),
                    if (canWrite) ...[
                      PopupMenuButton<String>(
                        onSelected: (k) => _triage(context, it, 'accept', kind: k),
                        itemBuilder: (_) => [
                          for (final k in ['feature', 'task', 'bug', 'goal', 'deficiency']) PopupMenuItem(value: k, child: Text('Accept as ${kindLabel(k).toLowerCase()}')),
                        ],
                        child: const Chip(avatar: Icon(Icons.check, size: 16), label: Text('Accept')),
                      ),
                      if (it.triage != 'later') ActionChip(label: const Text('Later'), onPressed: () => _triage(context, it, 'later')),
                      ActionChip(label: const Text('Decline'), onPressed: () => _triage(context, it, 'decline')),
                    ],
                  ]),
                ]),
              ),
            ),
          ),
      ]);
    });
  }
}
