import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../workspace/shell.dart';
import '../workspace/workspace_cubit.dart';

class ProjectsPage extends StatelessWidget {
  const ProjectsPage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final ws = context.watch<WorkspaceCubit>().state;
    return Scaffold(
      appBar: SlateAppBar(
        leading: const MenuButton(),
                title: 'All projects',
        actions: [
          if (ws.isAdmin)
            Padding(
              padding: const EdgeInsets.only(right: 12),
              child: FilledButton.icon(onPressed: () => _create(context), icon: const Icon(Icons.add), label: const Text('New project')),
            ),
        ],
      ),
      body: ws.projects.isEmpty
          ? EmptyView(
              icon: Icons.folder_open,
              text: ws.isAdmin ? 'Create your first project. A name is all it takes.' : 'You have not been added to any projects yet.',
              action: ws.isAdmin ? 'New project' : null,
              onAction: () => _create(context),
            )
          : Constrained(
              maxWidth: 900,
              child: GridView.extent(
                maxCrossAxisExtent: 420,
                mainAxisSpacing: 12,
                crossAxisSpacing: 12,
                childAspectRatio: 2.1,
                children: [
                  for (final p in ws.projects)
                    Card(
                      child: InkWell(
                        borderRadius: BorderRadius.circular(10),
                        onTap: () => context.go('/w/$slug/p/${p['key']}/board'),
                        child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisAlignment: MainAxisAlignment.center, children: [
                            Row(children: [
                              Container(width: 12, height: 12, decoration: BoxDecoration(color: hexColor(p['color']), shape: BoxShape.circle)),
                              const SizedBox(width: 8),
                              Expanded(child: Text('${p['name']}', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16))),
                              Text('${p['key']}', style: TextStyle(color: Theme.of(context).colorScheme.outline)),
                            ]),
                            const SizedBox(height: 10),
                            ProgressLine(p['progress'] is Map ? asJson(p['progress']) : null),
                            const SizedBox(height: 4),
                            Text('${asJson(p['counts'])['open'] ?? 0} open · ${asJson(p['counts'])['blocked'] ?? 0} blocked',
                                style: Theme.of(context).textTheme.bodySmall),
                          ]),
                        ),
                      ),
                    ),
                ],
              ),
            ),
    );
  }

  Future<void> _create(BuildContext context) async {
    final name = TextEditingController();
    final key = TextEditingController();
    var keyTouched = false;
    final wc = context.read<WorkspaceCubit>();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setState) => AlertDialog(
          title: const Text('New project'),
          content: Column(mainAxisSize: MainAxisSize.min, children: [
            TextField(
              controller: name,
              autofocus: true,
              decoration: const InputDecoration(labelText: 'Name'),
              onChanged: (v) {
                if (!keyTouched) {
                  final letters = v.toUpperCase().replaceAll(RegExp(r'[^A-Z0-9 ]'), '').trim();
                  final words = letters.split(RegExp(r'\s+')).where((w) => w.isNotEmpty).toList();
                  final suggestion = words.length >= 2 ? words.take(4).map((w) => w[0]).join() : (letters.length >= 3 ? letters.substring(0, 3) : letters);
                  setState(() => key.text = suggestion.replaceAll(' ', ''));
                }
              },
            ),
            const SizedBox(height: 12),
            TextField(
              controller: key,
              textCapitalization: TextCapitalization.characters,
              decoration: const InputDecoration(labelText: 'Key (used in item ids, e.g. BAG-12)'),
              onChanged: (_) => keyTouched = true,
            ),
          ]),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
          ],
        ),
      ),
    );
    if (ok != true || !context.mounted) return;
    Json? created;
    final done = await guard(context, () async {
      created = await wc.createProject(name.text.trim(), key.text.trim().toUpperCase());
    });
    if (done && context.mounted && created != null) context.go('/w/${wc.slug}/p/${created!['key']}/board');
  }
}
