import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/models.dart';
import '../../core/widgets.dart';
import '../workspace/workspace_cubit.dart';
import 'board_page.dart';
import 'project_cubit.dart';
import 'quick_add.dart';

/// Dense table with a bulk bar.
class ListView2 extends StatefulWidget {
  const ListView2({super.key, required this.slug, required this.myId, this.backlogOnly = false});
  final String slug;
  final String? myId;
  final bool backlogOnly;
  @override
  State<ListView2> createState() => _ListView2State();
}

class _ListView2State extends State<ListView2> {
  ItemFilter _filter = ItemFilter();
  final Set<String> _sel = {};
  String _sort = 'priority';

  int _rank(String p) => priorities.indexOf(p);

  @override
  Widget build(BuildContext context) {
    final ws = context.watch<WorkspaceCubit>().state;
    final st = context.watch<ProjectCubit>().state;
    var rows = st.items.where((i) => _filter.matches(i, widget.myId)).toList();
    if (widget.backlogOnly) rows = rows.where((i) => i.status == 'backlog' && i.sprintId == null).toList();
    rows.sort((a, b) {
      switch (_sort) {
        case 'status':
          return statuses.indexOf(a.status).compareTo(statuses.indexOf(b.status));
        case 'points':
          return (b.points ?? -1).compareTo(a.points ?? -1);
        case 'due':
          return (a.dueDate ?? '9999').compareTo(b.dueDate ?? '9999');
        case 'updated':
          return '${b.j['updated_at']}'.compareTo('${a.j['updated_at']}');
        default:
          final c = _rank(a.priority).compareTo(_rank(b.priority));
          return c != 0 ? c : a.position.compareTo(b.position);
      }
    });
    final wide = MediaQuery.of(context).size.width > 760;
    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (ws.canWrite) const QuickAddBar(),
          const SizedBox(height: 8),
          Row(children: [
            Expanded(child: FilterBar(filter: _filter, onChanged: (f) => setState(() => _filter = f))),
            PopupMenuButton<String>(
              tooltip: 'Sort',
              icon: const Icon(Icons.sort),
              onSelected: (v) => setState(() => _sort = v),
              itemBuilder: (_) => [
                for (final s in ['priority', 'status', 'points', 'due', 'updated'])
                  CheckedPopupMenuItem(value: s, checked: _sort == s, child: Text('Sort by $s')),
              ],
            ),
          ]),
        ]),
      ),
      if (_sel.isNotEmpty) _BulkBar(selected: _sel.toList(), onDone: () => setState(_sel.clear)),
      Expanded(
        child: rows.isEmpty
            ? const EmptyView(icon: Icons.checklist, text: 'Nothing matches. Add an item above.')
            : ListView.separated(
                itemCount: rows.length,
                separatorBuilder: (_, __) => const Divider(),
                itemBuilder: (context, i) {
                  final it = rows[i];
                  return InkWell(
                    onTap: () => context.go('/w/${widget.slug}/i/${it.key}'),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
                      child: Row(children: [
                        if (ws.canWrite)
                          Checkbox(
                            value: _sel.contains(it.key),
                            onChanged: (v) => setState(() => v == true ? _sel.add(it.key) : _sel.remove(it.key)),
                          ),
                        KindChip(it.kind, compact: true),
                        const SizedBox(width: 8),
                        SizedBox(width: 72, child: Text(it.key, style: TextStyle(fontSize: 12, color: Theme.of(context).colorScheme.outline))),
                        Expanded(
                          child: Text(it.title, maxLines: 1, overflow: TextOverflow.ellipsis,
                              style: TextStyle(decoration: it.status == 'done' ? TextDecoration.lineThrough : null)),
                        ),
                        if (it.blocked) const Padding(padding: EdgeInsets.only(left: 6), child: SmallChip('Blocked', color: Colors.red)),
                        if (wide) ...[
                          const SizedBox(width: 8),
                          SizedBox(width: 80, child: SmallChip(statusLabel(it.status))),
                          SizedBox(width: 60, child: Center(child: PointsBadge(it.points))),
                          SizedBox(width: 64, child: Text(shortDate(it.dueDate), style: TextStyle(fontSize: 12, color: it.overdue ? Colors.red : null))),
                        ],
                        const SizedBox(width: 8),
                        PriorityDot(it.priority),
                        const SizedBox(width: 10),
                        Avatar(it.assignee, size: 22),
                      ]),
                    ),
                  );
                },
              ),
      ),
    ]);
  }
}

class _BulkBar extends StatelessWidget {
  const _BulkBar({required this.selected, required this.onDone});
  final List<String> selected;
  final VoidCallback onDone;

  Future<void> _apply(BuildContext context, Json patch) async {
    final ok = await guard(context, () => context.read<ProjectCubit>().bulk(selected, patch));
    if (ok) onDone();
  }

  @override
  Widget build(BuildContext context) {
    final members = context.read<WorkspaceCubit>().state.members;
    return Material(
      color: Theme.of(context).colorScheme.primaryContainer,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
        child: Row(children: [
          Text('${selected.length} selected', style: const TextStyle(fontWeight: FontWeight.w600)),
          const Spacer(),
          PopupMenuButton<String>(
            child: const Padding(padding: EdgeInsets.all(8), child: Text('Status')),
            onSelected: (s) => _apply(context, {'status': s}),
            itemBuilder: (_) => [for (final s in statuses) PopupMenuItem(value: s, child: Text(statusLabel(s)))],
          ),
          PopupMenuButton<String>(
            child: const Padding(padding: EdgeInsets.all(8), child: Text('Assign')),
            onSelected: (u) => _apply(context, {'assignee_id': u.isEmpty ? null : u}),
            itemBuilder: (_) => [
              const PopupMenuItem(value: '', child: Text('Unassigned')),
              for (final m in members) PopupMenuItem(value: '${m['user_id']}', child: Text('${m['name']}')),
            ],
          ),
          PopupMenuButton<String>(
            child: const Padding(padding: EdgeInsets.all(8), child: Text('Priority')),
            onSelected: (p) => _apply(context, {'priority': p}),
            itemBuilder: (_) => [for (final p in priorities) PopupMenuItem(value: p, child: Text(p))],
          ),
          IconButton(icon: const Icon(Icons.close), onPressed: onDone),
        ]),
      ),
    );
  }
}
