import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/mountains.dart';
import '../../core/widgets.dart';
import '../workspace/shell.dart';
import '../workspace/workspace_cubit.dart';
import 'sprints_view.dart';

/// Sprints across every project the user can see: active first, then planned, then recent.
class SprintsPage extends StatelessWidget {
  const SprintsPage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    final projects = context.read<WorkspaceCubit>().state.projects;
    return BlocProvider(
      key: ValueKey('all-sprints-$slug'),
      create: (_) => LoadCubit<List<Json>>(() async {
        final out = <Json>[];
        for (final p in projects) {
          final r = asJson(await api.get('/workspaces/$slug/projects/${p['key']}/sprints', query: {'page_size': 50}));
          for (final s in asList(r['data'])) {
            out.add({...s, '_project_key': '${p['key']}', '_project_name': '${p['name']}'});
          }
        }
        int rank(Json s) => s['state'] == 'active' ? 0 : (s['state'] == 'planned' ? 1 : 2);
        out.sort((a, b) {
          final c = rank(a).compareTo(rank(b));
          return c != 0 ? c : '${b['start_date']}'.compareTo('${a['start_date']}');
        });
        return out;
      }),
      child: Scaffold(
        appBar: const SlateAppBar(leading: MenuButton(), title: 'Sprints'),
        body: BlocBuilder<LoadCubit<List<Json>>, Loaded<List<Json>>>(
          builder: (context, st) {
            if (st.data == null) {
              return st.error != null
                  ? ErrorView(message: st.error!, onRetry: () => context.read<LoadCubit<List<Json>>>().load())
                  : const LoadingView();
            }
            final list = st.data!;
            if (list.isEmpty) {
              return const EmptyView(icon: Icons.timelapse, text: 'No sprints yet. Open a project and add one from its Sprints tab.');
            }
            return Constrained(
              maxWidth: 900,
              child: ListView(padding: const EdgeInsets.all(16), children: [
                for (final s in list)
                  Card(
                    child: InkWell(
                      borderRadius: BorderRadius.circular(10),
                      onTap: () => context.go('/w/$slug/p/${s['_project_key']}/sprints'),
                      child: Padding(
                        padding: const EdgeInsets.all(14),
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Row(children: [
                            Expanded(
                              child: Text('${s['name']}', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
                            ),
                            SmallChip('${s['_project_key']}'),
                            const SizedBox(width: 6),
                            SmallChip('${s['state']}', color: s['state'] == 'active' ? const Color(0xFF16A34A) : null),
                          ]),
                          if ('${s['goal'] ?? ''}'.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 4), child: Text('${s['goal']}')),
                          const SizedBox(height: 4),
                          Text(
                            '${s['_project_name']} · ${shortDate(s['start_date'])} – ${shortDate(s['end_date'])}'
                            '${s['state'] == 'active' ? ' · ${s['days_left']} days left' : ''}',
                            style: Theme.of(context).textTheme.bodySmall,
                          ),
                          if (s['progress'] != null) ...[const SizedBox(height: 10), ProgressLine(asJson(s['progress']))],
                        ]),
                      ),
                    ),
                  ),
              ]),
            );
          },
        ),
      ),
    );
  }
}
