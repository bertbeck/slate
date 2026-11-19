import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../sprints/sprints_view.dart' show healthColor, healthLabel;
import '../workspace/shell.dart';

class DashboardPage extends StatelessWidget {
  const DashboardPage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('dash-$slug'),
      create: (_) => LoadCubit<Json>(() async => asJson(await api.get('/workspaces/$slug/dashboard'))),
      child: Scaffold(
        appBar: SlateAppBar(leading: const MenuButton(), title: 'Dashboard'),
        body: BlocBuilder<LoadCubit<Json>, Loaded<Json>>(builder: (context, st) {
          final d = st.data;
          if (d == null) return st.error != null ? ErrorView(message: st.error!) : const LoadingView();
          final sprints = asList(d['sprints']);
          final load = asList(d['workload']);
          final trend = asList(d['activity']);
          final stale = asList(d['stale_items']);
          final maxPts = load.fold<num>(1, (a, l) => ((l['points'] as num?) ?? 0) > a ? (l['points'] as num) : a);
          return Constrained(
            maxWidth: 900,
            child: ListView(children: [
              Wrap(spacing: 10, runSpacing: 10, children: [
                _Stat('Projects', '${d['project_count']}'),
                _Stat('Overdue', '${d['overdue']}', warn: ((d['overdue'] as num?) ?? 0) > 0),
                _Stat('Blocked', '${d['blocked']}', warn: ((d['blocked'] as num?) ?? 0) > 0),
                _Stat('Stale 7d+', '${d['stale']}'),
              ]),
              const SizedBox(height: 20),
              Text('Sprints', style: Theme.of(context).textTheme.titleMedium),
              const SizedBox(height: 8),
              for (final r in sprints)
                Card(
                  child: ListTile(
                    onTap: () => context.go('/w/$slug/p/${r['project_key']}/sprints'),
                    title: Text('${r['project_name']}  ·  ${r['project_key']}'),
                    subtitle: r['sprint'] == null
                        ? const Text('No active sprint')
                        : Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Text('${asJson(r['sprint'])['name']} · ${asJson(r['sprint'])['days_left']} days left'),
                            const SizedBox(height: 6),
                            ProgressLine(asJson(asJson(r['sprint'])['progress'])),
                          ]),
                    trailing: r['sprint'] == null
                        ? null
                        : SmallChip(healthLabel('${asJson(r['sprint'])['health']}'), color: healthColor('${asJson(r['sprint'])['health']}')),
                  ),
                ),
              const SizedBox(height: 20),
              if (stale.isNotEmpty) ...[
                Text('Still relevant?', style: Theme.of(context).textTheme.titleMedium),
                const SizedBox(height: 4),
                Text('In progress or in review, with no activity for a week.', style: Theme.of(context).textTheme.bodySmall),
                const SizedBox(height: 8),
                for (final it in stale) _StaleRow(slug: slug, item: it),
                const SizedBox(height: 20),
              ],
              Text('Workload (open points per person)', style: Theme.of(context).textTheme.titleMedium),
              const SizedBox(height: 8),
              Card(
                child: Padding(
                  padding: const EdgeInsets.all(16),
                  child: load.isEmpty
                      ? const Text('No assigned open work.')
                      : Column(children: [
                          for (final l in load)
                            Padding(
                              padding: const EdgeInsets.symmetric(vertical: 4),
                              child: Row(children: [
                                SizedBox(width: 140, child: Text('${l['name']}', maxLines: 1, overflow: TextOverflow.ellipsis)),
                                Expanded(
                                  child: LinearProgressIndicator(value: (((l['points'] as num?) ?? 0) / maxPts).toDouble().clamp(0.0, 1.0).toDouble(), minHeight: 10),
                                ),
                                const SizedBox(width: 10),
                                Text('${l['points']} pts · ${l['open']} items'),
                                if (l['overloaded'] == true) ...[const SizedBox(width: 8), const SmallChip('overloaded', color: Colors.red)],
                              ]),
                            ),
                        ]),
                ),
              ),
              const SizedBox(height: 20),
              Text('Activity, last 30 days', style: Theme.of(context).textTheme.titleMedium),
              const SizedBox(height: 8),
              Card(child: Padding(padding: const EdgeInsets.all(16), child: SizedBox(height: 90, child: _Bars(trend)))),
            ]),
          );
        }),
      ),
    );
  }
}

class _Stat extends StatelessWidget {
  const _Stat(this.label, this.value, {this.warn = false});
  final String label;
  final String value;
  final bool warn;
  @override
  Widget build(BuildContext context) => SizedBox(
        width: 140,
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(value, style: TextStyle(fontSize: 26, fontWeight: FontWeight.w800, color: warn ? Colors.red : null)),
              Text(label, style: Theme.of(context).textTheme.bodySmall),
            ]),
          ),
        ),
      );
}

class _Bars extends StatelessWidget {
  const _Bars(this.days);
  final List<Json> days;
  @override
  Widget build(BuildContext context) {
    if (days.isEmpty) return const Center(child: Text('No activity yet.'));
    final maxV = days.fold<num>(1, (a, d) => ((d['count'] as num?) ?? 0) > a ? (d['count'] as num) : a);
    final color = Theme.of(context).colorScheme.primary;
    return Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
      for (final d in days)
        Expanded(
          child: Tooltip(
            message: '${d['day']}: ${d['count']}',
            child: Container(
              margin: const EdgeInsets.symmetric(horizontal: 1),
              height: 8 + 80 * (((d['count'] as num?) ?? 0) / maxV).toDouble(),
              decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(2)),
            ),
          ),
        ),
    ]);
  }
}

/// One idle item with the three answers to "Still relevant?": keep, backlog, close.
class _StaleRow extends StatelessWidget {
  const _StaleRow({required this.slug, required this.item});
  final String slug;
  final Json item;

  Future<void> _do(BuildContext context, Future<void> Function(ApiClient api) act) async {
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<Json>>();
    final ok = await guard(context, () async {
      await act(api);
      await load.load(quiet: true);
    });
    if (ok && context.mounted) toast(context, 'Done.');
  }

  @override
  Widget build(BuildContext context) {
    final key = '${item['key']}';
    final base = '/workspaces/$slug/items/$key';
    return Card(
      child: ListTile(
        onTap: () => context.go('/w/$slug/i/$key'),
        title: Text('$key  ${item['title']}', maxLines: 1, overflow: TextOverflow.ellipsis),
        subtitle: Text('${item['status']} · last activity ${ago(item['last_activity_at'] as String?)}'),
        trailing: Wrap(spacing: 4, children: [
          TextButton(onPressed: () => _do(context, (api) => api.post('$base/keep')), child: const Text('Keep')),
          TextButton(onPressed: () => _do(context, (api) => api.patch(base, {'status': 'backlog'})), child: const Text('Backlog')),
          TextButton(onPressed: () => _do(context, (api) => api.patch(base, {'status': 'done'})), child: const Text('Close')),
        ]),
      ),
    );
  }
}
