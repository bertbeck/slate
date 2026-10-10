import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../projects/item_card.dart';
import '../projects/project_cubit.dart';
import '../workspace/workspace_cubit.dart';

Color healthColor(String h) {
  if (h.contains('behind') || h.contains('over')) return const Color(0xFFDC2626);
  if (h.contains('risk')) return const Color(0xFFD97706);
  if (h.contains('track') || h.contains('done')) return const Color(0xFF16A34A);
  return const Color(0xFF64748B);
}

String healthLabel(String h) => h.isEmpty ? '' : h.replaceAll('_', ' ');

class SprintsView extends StatelessWidget {
  const SprintsView({super.key, required this.slug, required this.projectKey});
  final String slug;
  final String projectKey;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('sprints-$slug-$projectKey'),
      create: (_) => LoadCubit<Json>(() async {
        final base = '/workspaces/$slug/projects/$projectKey';
        final list = asList(asJson(await api.get('$base/sprints', query: {'page_size': 100}))['data']);
        Json? active;
        for (final s in list) {
          if (s['state'] == 'active') active = asJson(await api.get('/workspaces/$slug/sprints/${s['id']}'));
        }
        final vel = asJson(await api.get('$base/velocity'));
        return {'sprints': list, 'active': active, 'velocity': vel};
      }),
      child: _SprintsBody(slug: slug, projectKey: projectKey),
    );
  }
}

class _SprintsBody extends StatelessWidget {
  const _SprintsBody({required this.slug, required this.projectKey});
  final String slug;
  final String projectKey;

  Future<void> _newSprint(BuildContext context) async {
    final ps = context.read<ProjectCubit>().state;
    final defDays = (asJson(ps.project['settings'])['default_sprint_days'] as num?)?.toInt() ?? 14;
    final days = TextEditingController(text: '$defDays');
    final goal = TextEditingController();
    final name = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('New sprint'),
        content: Column(mainAxisSize: MainAxisSize.min, children: [
          TextField(controller: goal, autofocus: true, decoration: const InputDecoration(labelText: 'Goal (one sentence)')),
          const SizedBox(height: 12),
          TextField(controller: days, keyboardType: TextInputType.number, decoration: const InputDecoration(labelText: 'Length in days')),
          const SizedBox(height: 12),
          TextField(controller: name, decoration: const InputDecoration(labelText: 'Name (optional)')),
        ]),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Create')),
        ],
      ),
    );
    if (ok != true || !context.mounted) return;
    await guard(context, () async {
      await context.read<ApiClient>().post('/workspaces/$slug/projects/$projectKey/sprints', {
        'goal': goal.text.trim(),
        'days': int.tryParse(days.text) ?? defDays,
        if (name.text.trim().isNotEmpty) 'name': name.text.trim(),
      });
      await context.read<LoadCubit<Json>>().load(quiet: true);
    });
  }

  @override
  Widget build(BuildContext context) {
    final canWrite = context.watch<WorkspaceCubit>().state.canWrite;
    return BlocBuilder<LoadCubit<Json>, Loaded<Json>>(builder: (context, st) {
      if (st.data == null) {
        return st.error != null
            ? ErrorView(message: st.error!, onRetry: () => context.read<LoadCubit<Json>>().load())
            : const LoadingView();
      }
      final d = st.data!;
      final sprints = asList(d['sprints']);
      final active = d['active'] == null ? null : asJson(d['active']);
      final planned = sprints.where((s) => s['state'] == 'planned').toList();
      final closed = sprints.where((s) => s['state'] == 'closed').toList();
      final vel = asJson(d['velocity']);
      return ListView(padding: const EdgeInsets.all(16), children: [
        Row(children: [
          Text('Sprints', style: Theme.of(context).textTheme.titleLarge),
          const Spacer(),
          if (canWrite) FilledButton.icon(onPressed: () => _newSprint(context), icon: const Icon(Icons.add), label: const Text('New sprint')),
        ]),
        const SizedBox(height: 12),
        if (active != null)
          _ActiveSprint(slug: slug, sprint: active)
        else
          const Card(child: Padding(padding: EdgeInsets.all(16), child: Text('No sprint is running. Plan one below and start it when ready.'))),
        const SizedBox(height: 16),
        for (final s in planned) _PlannedSprint(slug: slug, sprint: s, avg: (vel['average'] as num?)?.toDouble() ?? 0, hasActive: active != null),
        if (closed.isNotEmpty) ...[
          const SizedBox(height: 16),
          Text('Velocity', style: Theme.of(context).textTheme.titleMedium),
          const SizedBox(height: 8),
          _VelocityChart(points: asList(vel['data']), average: (vel['average'] as num?)?.toDouble() ?? 0),
          const SizedBox(height: 16),
          Text('Closed sprints', style: Theme.of(context).textTheme.titleMedium),
          for (final s in closed)
            ListTile(
              title: Text('${s['name']}'),
              subtitle: Text('${shortDate(s['start_date'])} – ${shortDate(s['end_date'])} · ${s['goal'] ?? ''}'),
              trailing: Text('${s['completed_points']}/${s['planned_points']} pts'),
            ),
        ],
      ]);
    });
  }
}

class _ActiveSprint extends StatelessWidget {
  const _ActiveSprint({required this.slug, required this.sprint});
  final String slug;
  final Json sprint;

  @override
  Widget build(BuildContext context) {
    final items = asItems(sprint['items']);
    final health = '${sprint['health'] ?? ''}';
    final burn = asList(sprint['burndown']);
    final canWrite = context.watch<WorkspaceCubit>().state.canWrite;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(child: Text('${sprint['name']}', style: Theme.of(context).textTheme.titleMedium)),
            SmallChip(healthLabel(health), color: healthColor(health)),
          ]),
          if ('${sprint['goal'] ?? ''}'.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 4), child: Text('${sprint['goal']}')),
          const SizedBox(height: 4),
          Text('${shortDate(sprint['start_date'])} – ${shortDate(sprint['end_date'])} · ${sprint['days_left']} days left',
              style: Theme.of(context).textTheme.bodySmall),
          const SizedBox(height: 12),
          ProgressLine(asJson(sprint['progress'])),
          const SizedBox(height: 16),
          SizedBox(height: 140, child: CustomPaint(painter: BurndownPainter(burn, Theme.of(context).colorScheme), size: Size.infinite)),
          const SizedBox(height: 16),
          Wrap(spacing: 12, runSpacing: 12, children: [
            for (final s in ['todo', 'doing', 'review', 'done', 'backlog'])
              if (items.any((i) => i.status == s))
                SizedBox(
                  width: 260,
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text('${statusLabel(s)} · ${items.where((i) => i.status == s).length}', style: const TextStyle(fontWeight: FontWeight.w700)),
                    const SizedBox(height: 6),
                    for (final it in items.where((i) => i.status == s))
                      Padding(
                        padding: const EdgeInsets.only(bottom: 6),
                        child: ItemCard(item: it, onTap: () => context.go('/w/$slug/i/${it.key}')),
                      ),
                  ]),
                ),
          ]),
          if (canWrite) ...[
            const SizedBox(height: 16),
            Align(
              alignment: Alignment.centerRight,
              child: OutlinedButton.icon(
                icon: const Icon(Icons.flag_circle_outlined),
                label: const Text('Close sprint'),
                onPressed: () => _closeDialog(context, slug, sprint),
              ),
            ),
          ],
        ]),
      ),
    );
  }
}

Future<void> _closeDialog(BuildContext context, String slug, Json sprint) async {
  final items = asItems(sprint['items']).where((i) => i.status != 'done').toList();
  final choice = <String, String>{for (final i in items) i.key: 'next'};
  final api = context.read<ApiClient>();
  final load = context.read<LoadCubit<Json>>();
  final pc = context.read<ProjectCubit>();
  final done = await showDialog<bool>(
    context: context,
    builder: (ctx) => StatefulBuilder(
      builder: (ctx, setState) => AlertDialog(
        title: Text('Close ${sprint['name']}'),
        content: SizedBox(
          width: 520,
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(items.isEmpty
                ? 'Everything is done. Nice and quiet.'
                : '${items.length} unfinished — choose where each goes:'),
            const SizedBox(height: 8),
            Flexible(
              child: ListView(shrinkWrap: true, children: [
                for (final i in items)
                  ListTile(
                    dense: true,
                    title: Text('${i.key} ${i.title}', maxLines: 1, overflow: TextOverflow.ellipsis),
                    trailing: SegmentedButton<String>(
                      showSelectedIcon: false,
                      segments: const [
                        ButtonSegment(value: 'next', label: Text('Next')),
                        ButtonSegment(value: 'backlog', label: Text('Backlog')),
                      ],
                      selected: {choice[i.key]!},
                      onSelectionChanged: (s) => setState(() => choice[i.key] = s.first),
                    ),
                  ),
              ]),
            ),
          ]),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Close sprint')),
        ],
      ),
    ),
  );
  if (done != true || !context.mounted) return;
  await guard(context, () async {
    await api.post('/workspaces/$slug/sprints/${sprint['id']}/close', {'carry': 'next', 'per_item': choice});
    await load.load(quiet: true);
    await pc.load(quiet: true);
  });
}

class _PlannedSprint extends StatelessWidget {
  const _PlannedSprint({required this.slug, required this.sprint, required this.avg, required this.hasActive});
  final String slug;
  final Json sprint;
  final double avg;
  final bool hasActive;

  @override
  Widget build(BuildContext context) {
    final ps = context.watch<ProjectCubit>().state;
    final canWrite = context.watch<WorkspaceCubit>().state.canWrite;
    final id = '${sprint['id']}';
    final inSprint = ps.items.where((i) => i.sprintId == id).toList();
    final backlog = ps.items.where((i) => i.sprintId == null && i.status != 'done' && i.kind != 'goal').toList()
      ..sort((a, b) => priorities.indexOf(a.priority).compareTo(priorities.indexOf(b.priority)));
    final pts = inSprint.fold<int>(0, (a, i) => a + (i.points ?? 0));
    final over = avg > 0 && pts > avg * 1.1;
    Future<void> setSprint(Item it, String? sid) => guard(context, () async {
          await context.read<ProjectCubit>().patch(it.key, {'sprint_id': sid});
        }).then((_) {});
    return Card(
      child: ExpansionTile(
        initiallyExpanded: !hasActive || inSprint.isNotEmpty,
        shape: const Border(),
        title: Text('${sprint['name']} · planned', style: const TextStyle(fontWeight: FontWeight.w700)),
        subtitle: Text(
          '$pts pts planned${avg > 0 ? ' · average velocity ${avg.toStringAsFixed(1)}' : ''} · ${sprint['days']} days',
          style: TextStyle(color: over ? const Color(0xFFD97706) : null),
        ),
        childrenPadding: const EdgeInsets.all(12),
        children: [
          if (over)
            const Padding(
              padding: EdgeInsets.only(bottom: 8),
              child: Row(children: [
                Icon(Icons.warning_amber, color: Color(0xFFD97706), size: 18),
                SizedBox(width: 6),
                Expanded(child: Text('More than the team usually finishes. Consider trimming.')),
              ]),
            ),
          LayoutBuilder(builder: (context, c) {
            final wide = c.maxWidth > 640;
            final left = _pane(context, 'Backlog', backlog, Icons.add, canWrite ? (it) => setSprint(it, id) : null);
            final right = _pane(context, 'In this sprint', inSprint, Icons.remove, canWrite ? (it) => setSprint(it, null) : null);
            return wide
                ? Row(crossAxisAlignment: CrossAxisAlignment.start, children: [Expanded(child: left), const SizedBox(width: 16), Expanded(child: right)])
                : Column(children: [right, const SizedBox(height: 16), left]);
          }),
          if (canWrite && !hasActive)
            Align(
              alignment: Alignment.centerRight,
              child: Padding(
                padding: const EdgeInsets.only(top: 12),
                child: FilledButton.icon(
                  icon: const Icon(Icons.play_arrow),
                  label: const Text('Start sprint'),
                  onPressed: () => guard(context, () async {
                    await context.read<ApiClient>().post('/workspaces/$slug/sprints/$id/start');
                    await context.read<LoadCubit<Json>>().load(quiet: true);
                  }),
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget _pane(BuildContext context, String title, List<Item> items, IconData icon, void Function(Item)? onTap) {
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text('$title · ${items.length}', style: const TextStyle(fontWeight: FontWeight.w700)),
      const SizedBox(height: 4),
      if (items.isEmpty) const Padding(padding: EdgeInsets.all(8), child: Text('Nothing here.')),
      for (final it in items.take(60))
        ListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          leading: KindChip(it.kind, compact: true),
          title: Text(it.title, maxLines: 1, overflow: TextOverflow.ellipsis),
          subtitle: Text(it.key),
          trailing: Row(mainAxisSize: MainAxisSize.min, children: [
            PointsBadge(it.points),
            if (onTap != null) IconButton(icon: Icon(icon, size: 18), onPressed: () => onTap(it)),
          ]),
        ),
    ]);
  }
}

class BurndownPainter extends CustomPainter {
  BurndownPainter(this.points, this.cs);
  final List<Json> points;
  final ColorScheme cs;

  @override
  void paint(Canvas canvas, Size size) {
    if (points.length < 2) return;
    double maxV = 1;
    for (final p in points) {
      maxV = [maxV, (p['ideal'] as num?)?.toDouble() ?? 0, (p['remaining'] as num?)?.toDouble() ?? 0].reduce((a, b) => a > b ? a : b);
    }
    const pad = 8.0;
    final w = size.width - pad * 2;
    final h = size.height - pad * 2;
    Offset at(int i, double v) => Offset(pad + w * i / (points.length - 1), pad + h * (1 - v / maxV));
    final grid = Paint()..color = cs.outlineVariant..strokeWidth = 1;
    canvas.drawLine(Offset(pad, pad + h), Offset(pad + w, pad + h), grid);
    final ideal = Paint()..color = cs.outline..strokeWidth = 1.5..style = PaintingStyle.stroke;
    final path = Path();
    for (var i = 0; i < points.length; i++) {
      final o = at(i, ((points[i]['ideal'] as num?) ?? 0).toDouble());
      i == 0 ? path.moveTo(o.dx, o.dy) : path.lineTo(o.dx, o.dy);
    }
    canvas.drawPath(path, ideal);
    final actual = Paint()..color = cs.primary..strokeWidth = 2.5..style = PaintingStyle.stroke;
    final ap = Path();
    var started = false;
    for (var i = 0; i < points.length; i++) {
      final r = points[i]['remaining'];
      if (r == null) continue;
      final o = at(i, (r as num).toDouble());
      if (!started) {
        ap.moveTo(o.dx, o.dy);
        started = true;
      } else {
        ap.lineTo(o.dx, o.dy);
      }
    }
    canvas.drawPath(ap, actual);
  }

  @override
  bool shouldRepaint(covariant BurndownPainter old) => old.points != points;
}

class _VelocityChart extends StatelessWidget {
  const _VelocityChart({required this.points, required this.average});
  final List<Json> points;
  final double average;

  @override
  Widget build(BuildContext context) {
    if (points.isEmpty) return const SizedBox.shrink();
    final cs = Theme.of(context).colorScheme;
    double maxV = average;
    for (final p in points) {
      maxV = [maxV, ((p['planned_points'] as num?) ?? 0).toDouble()].reduce((a, b) => a > b ? a : b);
    }
    if (maxV <= 0) maxV = 1;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          for (final p in points)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 3),
              child: Row(children: [
                SizedBox(width: 90, child: Text('${p['name']}', maxLines: 1, overflow: TextOverflow.ellipsis)),
                Expanded(
                  child: Stack(children: [
                    FractionallySizedBox(
                      widthFactor: (((p['planned_points'] as num?) ?? 0) / maxV).clamp(0.0, 1.0).toDouble(),
                      child: Container(height: 14, decoration: BoxDecoration(color: cs.surfaceContainerHighest, borderRadius: BorderRadius.circular(4))),
                    ),
                    FractionallySizedBox(
                      widthFactor: (((p['completed_points'] as num?) ?? 0) / maxV).clamp(0.0, 1.0).toDouble(),
                      child: Container(height: 14, decoration: BoxDecoration(color: cs.primary, borderRadius: BorderRadius.circular(4))),
                    ),
                  ]),
                ),
                const SizedBox(width: 8),
                Text('${p['completed_points']}/${p['planned_points']}'),
              ]),
            ),
          const SizedBox(height: 6),
          Text('Average of the last closed sprints: ${average.toStringAsFixed(1)} points. Bars: completed (dark) of planned (light).',
              style: Theme.of(context).textTheme.bodySmall),
        ]),
      ),
    );
  }
}
