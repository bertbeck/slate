import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../workspace/shell.dart';
import '../workspace/workspace_cubit.dart';

class NotificationsPage extends StatelessWidget {
  const NotificationsPage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('notif-$slug'),
      create: (_) => LoadCubit<List<Json>>(() async => asList(asJson(await api.get('/me/notifications', query: {'page_size': 100}))['data'])),
      child: BlocBuilder<LoadCubit<List<Json>>, Loaded<List<Json>>>(builder: (context, st) {
        final rows = st.data;
        return Scaffold(
          appBar: SlateAppBar(
            leading: const MenuButton(),
                        title: 'Notifications',
            actions: [
              TextButton(
                onPressed: () async {
                  final load = context.read<LoadCubit<List<Json>>>();
                  final wc = context.read<WorkspaceCubit>();
                  await guard(context, () async {
                    await api.post('/me/notifications/read', {'all': true});
                    await load.load(quiet: true);
                    await wc.refreshUnread();
                  });
                },
                child: const Text('Mark all read'),
              ),
            ],
          ),
          body: rows == null
              ? (st.error != null ? ErrorView(message: st.error!) : const LoadingView())
              : rows.isEmpty
                  ? const EmptyView(icon: Icons.notifications_none, text: 'Nothing new. Mentions, assignments and verification requests show up here.')
                  : Constrained(
                      maxWidth: 760,
                      child: ListView.separated(
                        itemCount: rows.length,
                        separatorBuilder: (_, __) => const Divider(),
                        itemBuilder: (context, i) {
                          final n = rows[i];
                          final unread = n['read_at'] == null;
                          return ListTile(
                            leading: Icon(_icon('${n['kind']}'), color: unread ? Theme.of(context).colorScheme.primary : null),
                            title: Text('${n['title']}', style: TextStyle(fontWeight: unread ? FontWeight.w700 : null)),
                            subtitle: Text('${n['body'] ?? ''}'.isEmpty ? ago(n['created_at'] as String?) : '${n['body']} · ${ago(n['created_at'] as String?)}', maxLines: 2),
                            onTap: () async {
                              final wc = context.read<WorkspaceCubit>();
                              final key = '${n['item_key'] ?? ''}';
                              try {
                                await api.post('/me/notifications/read', {'ids': [n['id']]});
                                wc.refreshUnread();
                              } catch (_) {}
                              if (key.isNotEmpty && context.mounted) context.go('/w/$slug/i/$key');
                            },
                          );
                        },
                      ),
                    ),
        );
      }),
    );
  }

  IconData _icon(String k) => switch (k) {
        'mention' => Icons.alternate_email,
        'assigned' => Icons.person_add_alt,
        'comment' => Icons.chat_bubble_outline,
        'verify' => Icons.verified_outlined,
        _ => Icons.notifications_outlined,
      };
}
