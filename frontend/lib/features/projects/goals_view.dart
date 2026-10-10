import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/widgets.dart';
import '../workspace/workspace_cubit.dart';
import 'create_item_sheet.dart';
import 'project_cubit.dart';

class GoalsView extends StatelessWidget {
  const GoalsView({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final st = context.watch<ProjectCubit>().state;
    final canWrite = context.watch<WorkspaceCubit>().state.canWrite;
    final goals = st.items.where((i) => i.kind == 'goal').toList();
    return ListView(padding: const EdgeInsets.all(16), children: [
      Row(children: [
        Text('Goals', style: Theme.of(context).textTheme.titleLarge),
        const Spacer(),
        if (canWrite) FilledButton.icon(onPressed: () => showCreateItemSheet(context, kind: 'goal'), icon: const Icon(Icons.add), label: const Text('New goal')),
      ]),
      const SizedBox(height: 12),
      if (goals.isEmpty)
        EmptyView(
          icon: Icons.flag_outlined,
          text: 'Goals are outcomes you can finish. Add one, then give it child items.',
          action: canWrite ? 'New goal' : null,
          onAction: () => showCreateItemSheet(context, kind: 'goal'),
        ),
      for (final g in goals)
        Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: Card(
            child: InkWell(
              borderRadius: BorderRadius.circular(10),
              onTap: () => context.go('/w/$slug/i/${g.key}'),
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                  Row(children: [
                    const KindChip('goal', compact: true),
                    const SizedBox(width: 8),
                    Expanded(child: Text(g.title, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16))),
                    Text(g.key, style: TextStyle(color: Theme.of(context).colorScheme.outline)),
                  ]),
                  const SizedBox(height: 12),
                  g.childCount == 0
                      ? Text('No child items yet.', style: Theme.of(context).textTheme.bodySmall)
                      : ProgressLine(g.progress),
                ]),
              ),
            ),
          ),
        ),
    ]);
  }
}
