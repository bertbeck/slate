import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/models.dart';
import '../../core/widgets.dart';
import '../workspace/workspace_cubit.dart';
import 'item_card.dart';
import 'project_cubit.dart';
import 'quick_add.dart';

/// Filters shared by board and list.
class ItemFilter {
  ItemFilter({this.mine = false, this.kind, this.text = '', this.blockedOnly = false});
  final bool mine;
  final String? kind;
  final String text;
  final bool blockedOnly;

  ItemFilter copy({bool? mine, String? kind, bool clearKind = false, String? text, bool? blockedOnly}) => ItemFilter(
        mine: mine ?? this.mine,
        kind: clearKind ? null : (kind ?? this.kind),
        text: text ?? this.text,
        blockedOnly: blockedOnly ?? this.blockedOnly,
      );

  bool matches(Item i, String? myId) {
    if (mine && i.assignee?.id != myId) return false;
    if (kind != null && i.kind != kind) return false;
    if (blockedOnly && !i.blocked) return false;
    if (text.isNotEmpty) {
      final t = text.toLowerCase();
      if (!i.title.toLowerCase().contains(t) && !i.key.toLowerCase().contains(t)) return false;
    }
    return true;
  }
}

class FilterBar extends StatelessWidget {
  const FilterBar({super.key, required this.filter, required this.onChanged});
  final ItemFilter filter;
  final ValueChanged<ItemFilter> onChanged;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      child: Row(children: [
        SizedBox(
          width: 180,
          child: TextField(
            decoration: const InputDecoration(hintText: 'Filter…', prefixIcon: Icon(Icons.filter_list, size: 18)),
            onChanged: (v) => onChanged(filter.copy(text: v)),
          ),
        ),
        const SizedBox(width: 8),
        FilterChip(label: const Text('Mine'), selected: filter.mine, onSelected: (v) => onChanged(filter.copy(mine: v))),
        const SizedBox(width: 6),
        FilterChip(label: const Text('Blocked'), selected: filter.blockedOnly, onSelected: (v) => onChanged(filter.copy(blockedOnly: v))),
        const SizedBox(width: 6),
        for (final k in ['task', 'bug', 'feature', 'issue', 'deficiency'])
          Padding(
            padding: const EdgeInsets.only(right: 6),
            child: FilterChip(
              avatar: Icon(kindIcon(k), size: 14, color: kindColor(k)),
              label: Text(kindLabel(k)),
              selected: filter.kind == k,
              onSelected: (v) => onChanged(v ? filter.copy(kind: k) : filter.copy(clearKind: true)),
            ),
          ),
      ]),
    );
  }
}

class BoardView extends StatefulWidget {
  const BoardView({super.key, required this.slug, required this.myId});
  final String slug;
  final String? myId;
  @override
  State<BoardView> createState() => _BoardViewState();
}

class _BoardViewState extends State<BoardView> {
  ItemFilter _filter = ItemFilter();

  @override
  Widget build(BuildContext context) {
    final ws = context.watch<WorkspaceCubit>().state;
    final st = context.watch<ProjectCubit>().state;
    return Column(children: [
      Padding(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          if (ws.canWrite) const QuickAddBar(),
          const SizedBox(height: 8),
          FilterBar(filter: _filter, onChanged: (f) => setState(() => _filter = f)),
        ]),
      ),
      Expanded(
        child: ListView(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
          children: [
            for (final s in statuses)
              _Column(
                status: s,
                slug: widget.slug,
                canWrite: ws.canWrite,
                items: st.byStatus(s).where((i) => _filter.matches(i, widget.myId)).toList(),
              ),
          ],
        ),
      ),
    ]);
  }
}

class _Column extends StatelessWidget {
  const _Column({required this.status, required this.items, required this.slug, required this.canWrite});
  final String status;
  final List<Item> items;
  final String slug;
  final bool canWrite;

  Future<void> _drop(BuildContext context, Item it, int? index) async {
    if (!canWrite) return;
    if (it.status == status && index == null && items.isNotEmpty && items.last.key == it.key) return;
    await guard(context, () => context.read<ProjectCubit>().move(it, status, index: index));
  }

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    final points = items.fold<int>(0, (a, i) => a + (i.points ?? 0));
    final isDark = Theme.of(context).brightness == Brightness.dark;
    final tone = _statusTone(status);
    return Container(
      width: 290,
      margin: const EdgeInsets.only(right: 12),
      decoration: BoxDecoration(color: Theme.of(context).brightness == Brightness.dark ? cs.surfaceContainerLow : const Color(0xFFEAE8F6), borderRadius: BorderRadius.circular(14)),
      child: DragTarget<Item>(
        onWillAcceptWithDetails: (_) => canWrite,
        onAcceptWithDetails: (d) => _drop(context, d.data, null),
        builder: (context, candidate, _) {
          return Container(
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: candidate.isNotEmpty ? cs.primary : Colors.transparent, width: 2),
            ),
            child: Column(children: [
              Container(
                decoration: BoxDecoration(color: isDark ? null : tone.$1, borderRadius: const BorderRadius.vertical(top: Radius.circular(12))),
                padding: const EdgeInsets.fromLTRB(12, 10, 12, 8),
                child: Row(children: [
                  Text(statusLabel(status), style: TextStyle(fontWeight: FontWeight.w700, color: isDark ? null : tone.$2)),
                  const SizedBox(width: 8),
                  Text('${items.length}', style: TextStyle(color: isDark ? cs.outline : tone.$2.withValues(alpha: 0.75))),
                  const Spacer(),
                  if (points > 0) Text('$points pts', style: TextStyle(color: cs.outline, fontSize: 12)),
                ]),
              ),
              Expanded(
                child: items.isEmpty
                    ? Center(child: Text(canWrite ? 'Drop here' : 'Nothing here', style: TextStyle(color: cs.outline)))
                    : ListView.builder(
                        padding: const EdgeInsets.fromLTRB(8, 0, 8, 8),
                        itemCount: items.length,
                        itemBuilder: (context, i) {
                          final it = items[i];
                          final card = Padding(
                            padding: const EdgeInsets.only(bottom: 8),
                            child: ItemCard(item: it, onTap: () => context.go('/w/$slug/i/${it.key}')),
                          );
                          return DragTarget<Item>(
                            onWillAcceptWithDetails: (d) => canWrite && d.data.key != it.key,
                            onAcceptWithDetails: (d) => _drop(context, d.data, i),
                            builder: (context, cand, _) => LongPressDraggable<Item>(
                              data: it,
                              maxSimultaneousDrags: canWrite ? 1 : 0,
                              feedback: Material(
                                color: Colors.transparent,
                                child: SizedBox(width: 270, child: Opacity(opacity: 0.9, child: ItemCard(item: it, onTap: () {}))),
                              ),
                              childWhenDragging: Opacity(opacity: 0.3, child: card),
                              child: Container(
                                decoration: BoxDecoration(
                                  border: Border(top: BorderSide(color: cand.isNotEmpty ? cs.primary : Colors.transparent, width: 2)),
                                ),
                                child: card,
                              ),
                            ),
                          );
                        },
                      ),
              ),
            ]),
          );
        },
      ),
    );
  }
}

/// Header tint and text colour per status (light theme).
(Color, Color) _statusTone(String s) => switch (s) {
      'todo' => (const Color(0xFFD3DDF7), const Color(0xFF2C4B9A)),
      'doing' => (const Color(0xFFCFE6FA), const Color(0xFF1F5F95)),
      'review' => (const Color(0xFFF8E7C4), const Color(0xFF8A5A0B)),
      'done' => (const Color(0xFFD5EDDC), const Color(0xFF2D6A3E)),
      _ => (const Color(0xFFDDDBE8), const Color(0xFF4A4866)),
    };
