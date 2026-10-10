import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../auth/auth_cubit.dart';
import 'shell.dart';
import 'workspace_cubit.dart';

const roles = ['owner', 'admin', 'member', 'guest'];

class PeoplePage extends StatelessWidget {
  const PeoplePage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    final wc = context.watch<WorkspaceCubit>();
    final isAdmin = wc.state.isAdmin;
    return BlocProvider(
      key: ValueKey('people-$slug'),
      create: (_) => LoadCubit<List<Json>>(() async {
        if (!isAdmin) return [];
        return asList(asJson(await api.get('/workspaces/$slug/invitations', query: {'page_size': 100}))['data']);
      }),
      child: BlocBuilder<LoadCubit<List<Json>>, Loaded<List<Json>>>(builder: (context, st) {
        final invites = (st.data ?? []).where((i) => i['status'] == 'pending').toList();
        final me = context.read<AuthCubit>().state.user?['id'];
        return Scaffold(
          appBar: SlateAppBar(
            leading: const MenuButton(),
                        title: 'People',
            actions: [
              if (isAdmin)
                Padding(
                  padding: const EdgeInsets.only(right: 12),
                  child: FilledButton.icon(
                    icon: const Icon(Icons.person_add_alt_1),
                    label: const Text('Invite'),
                    onPressed: () => _invite(context, slug),
                  ),
                ),
            ],
          ),
          body: Constrained(
            maxWidth: 760,
            child: ListView(children: [
              for (final m in wc.state.members)
                ListTile(
                  leading: Avatar(Person('${m['user_id']}', '${m['name']}', '${m['email']}'), size: 32),
                  title: Text('${m['name']}${'${m['user_id']}' == '$me' ? ' (you)' : ''}'),
                  subtitle: Text('${m['email']}'),
                  trailing: isAdmin && '${m['user_id']}' != '$me'
                      ? PopupMenuButton<String>(
                          onSelected: (v) async {
                            final w = context.read<WorkspaceCubit>();
                            await guard(context, () async {
                              if (v == 'remove') {
                                await api.delete('/workspaces/$slug/members/${m['user_id']}');
                              } else {
                                await api.patch('/workspaces/$slug/members/${m['user_id']}', {'role': v});
                              }
                              await w.load();
                            });
                          },
                          itemBuilder: (_) => [
                            for (final r in roles) PopupMenuItem(value: r, child: Text('Make $r')),
                            const PopupMenuDivider(),
                            const PopupMenuItem(value: 'remove', child: Text('Remove from workspace')),
                          ],
                          child: Chip(label: Text('${m['role']}')),
                        )
                      : Chip(label: Text('${m['role']}')),
                ),
              if (invites.isNotEmpty) ...[
                const Padding(padding: EdgeInsets.fromLTRB(16, 20, 16, 4), child: Text('PENDING INVITATIONS', style: TextStyle(fontSize: 11, fontWeight: FontWeight.w700, letterSpacing: 0.8))),
                for (final i in invites)
                  ListTile(
                    leading: const Icon(Icons.mail_outline),
                    title: Text('${i['email']}'),
                    subtitle: Text('${i['role']} · expires ${shortDate(i['expires_at'] as String?)}'),
                    trailing: Row(mainAxisSize: MainAxisSize.min, children: [
                      if (i['dev_link'] != null)
                        IconButton(
                          tooltip: 'Copy invite link (dev)',
                          icon: const Icon(Icons.link),
                          onPressed: () {
                            Clipboard.setData(ClipboardData(text: '${i['dev_link']}'));
                            toast(context, 'Invite link copied');
                          },
                        ),
                      TextButton(
                        onPressed: () => guard(context, () async {
                          final load = context.read<LoadCubit<List<Json>>>();
                          await api.post('/workspaces/$slug/invitations/${i['id']}/resend');
                          await load.load(quiet: true);
                        }),
                        child: const Text('Resend'),
                      ),
                      TextButton(
                        onPressed: () => guard(context, () async {
                          final load = context.read<LoadCubit<List<Json>>>();
                          await api.delete('/workspaces/$slug/invitations/${i['id']}');
                          await load.load(quiet: true);
                        }),
                        child: const Text('Revoke'),
                      ),
                    ]),
                  ),
              ],
            ]),
          ),
        );
      }),
    );
  }

  Future<void> _invite(BuildContext context, String slug) async {
    final emails = TextEditingController();
    var role = 'member';
    final projects = context.read<WorkspaceCubit>().state.projects;
    final picked = <String>{};
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<List<Json>>>();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setState) => AlertDialog(
          title: const Text('Invite people'),
          content: SizedBox(
            width: 440,
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
              TextField(controller: emails, autofocus: true, minLines: 2, maxLines: 5, decoration: const InputDecoration(labelText: 'Emails (comma or line separated)')),
              const SizedBox(height: 12),
              DropdownButtonFormField<String>(
                initialValue: role,
                decoration: const InputDecoration(labelText: 'Role'),
                items: const [
                  DropdownMenuItem(value: 'admin', child: Text('Admin — manage people and projects')),
                  DropdownMenuItem(value: 'member', child: Text('Member — work on everything they can see')),
                  DropdownMenuItem(value: 'guest', child: Text('Guest — see chosen projects, suggest only')),
                ],
                onChanged: (v) => setState(() => role = v ?? 'member'),
              ),
              if (role == 'guest') ...[
                const SizedBox(height: 12),
                const Text('Guest can see these projects:'),
                for (final p in projects)
                  CheckboxListTile(
                    dense: true,
                    value: picked.contains('${p['id']}'),
                    title: Text('${p['name']}'),
                    onChanged: (v) => setState(() => v == true ? picked.add('${p['id']}') : picked.remove('${p['id']}')),
                  ),
              ],
            ]),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
            FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Send invitations')),
          ],
        ),
      ),
    );
    if (ok != true || !context.mounted) return;
    final list = emails.text.split(RegExp(r'[,\s;]+')).where((e) => e.contains('@')).toList();
    await guard(context, () async {
      final r = asJson(await api.post('/workspaces/$slug/invitations', {'emails': list, 'role': role, if (role == 'guest') 'project_ids': picked.toList()}));
      await load.load(quiet: true);
      final rows = asList(r['data']);
      final failed = rows.where((x) => x['note'] != null && '${x['note']}'.isNotEmpty).map((x) => '${x['email']}: ${x['note']}').toList();
      if (context.mounted) toast(context, failed.isEmpty ? 'Invitations sent' : failed.join('\n'));
    });
  }
}
