import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/plugins.dart';
import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../auth/auth_cubit.dart';
import 'shell.dart';
import 'workspace_cubit.dart';

class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final ws = context.watch<WorkspaceCubit>().state;
    final auth = context.watch<AuthCubit>();
    final api = context.read<ApiClient>();
    final user = auth.state.user ?? {};
    return Scaffold(
      appBar: SlateAppBar(leading: const MenuButton(), title: 'Settings'),
      body: Constrained(
        maxWidth: 720,
        child: ListView(children: [
          _Card(title: 'Your profile', children: [
            TextFormField(
              initialValue: '${user['name'] ?? ''}',
              decoration: const InputDecoration(labelText: 'Name'),
              onFieldSubmitted: (v) => guard(context, () => auth.updateProfile({'name': v.trim()})),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('Email me the daily digest'),
              subtitle: const Text('One short email a day: what changed, what is overdue, what is blocked.'),
              value: user['digest_opt_in'] == true,
              onChanged: (v) => guard(context, () => auth.updateProfile({'digest_opt_in': v})),
            ),
          ]),
          if (ws.isAdmin)
            _Card(title: 'Workspace', children: [
              TextFormField(
                initialValue: ws.name,
                decoration: const InputDecoration(labelText: 'Workspace name'),
                onFieldSubmitted: (v) => guard(context, () async {
                  await api.patch('/workspaces/$slug', {'name': v.trim()});
                  await context.read<WorkspaceCubit>().load();
                  await auth.refresh();
                }),
              ),
              const SizedBox(height: 12),
              TextFormField(
                initialValue: '${ws.workspace['slack_webhook_url'] ?? ''}',
                decoration: const InputDecoration(labelText: 'Slack webhook URL (optional, for the daily digest)'),
                onFieldSubmitted: (v) => guard(context, () async {
                  await api.patch('/workspaces/$slug', {'slack_webhook_url': v.trim()});
                  await context.read<WorkspaceCubit>().load();
                }),
              ),
              const SizedBox(height: 12),
              DropdownButtonFormField<int>(
                initialValue: (ws.workspace['digest_hour'] as num?)?.toInt() ?? 8,
                decoration: const InputDecoration(labelText: 'Send the digest at'),
                items: [for (var h = 0; h < 24; h++) DropdownMenuItem(value: h, child: Text('${h.toString().padLeft(2, '0')}:00'))],
                onChanged: (v) => v == null
                    ? null
                    : guard(context, () async {
                        await api.patch('/workspaces/$slug', {'digest_hour': v});
                        await context.read<WorkspaceCubit>().load();
                      }),
              ),
              const SizedBox(height: 12),
              Align(
                alignment: Alignment.centerLeft,
                child: OutlinedButton.icon(
                  icon: const Icon(Icons.send_outlined),
                  label: const Text('Send the digest now'),
                  onPressed: () => guard(context, () async {
                    final r = asJson(await api.post('/workspaces/$slug/digest/send'));
                    if (context.mounted) toast(context, 'Sent ${r['emails']} emails${r['slack'] == true ? ' and posted to Slack' : ''}.');
                  }),
                ),
              ),
            ]),
          ...pluginSettingsSections(context, slug, ws),
          if (!ws.isGuest) _TokensCard(slug: slug),
          _Card(title: 'Your data', children: [
            Text('Everything is yours. Download it or delete your account at any time.', style: Theme.of(context).textTheme.bodySmall),
            const SizedBox(height: 8),
            Wrap(spacing: 8, children: [
              OutlinedButton(
                onPressed: () => guard(context, () async {
                  final r = await api.get('/me/export');
                  await Clipboard.setData(ClipboardData(text: r.toString()));
                  if (context.mounted) toast(context, 'Export copied to the clipboard');
                }),
                child: const Text('Copy my data export'),
              ),
              OutlinedButton(onPressed: () => context.read<AuthCubit>().signOut(), child: const Text('Sign out')),
            ]),
          ]),
        ]),
      ),
    );
  }
}

class _Card extends StatelessWidget {
  const _Card({required this.title, required this.children});
  final String title;
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(title, style: Theme.of(context).textTheme.titleMedium),
              const SizedBox(height: 12),
              ...children,
            ]),
          ),
        ),
      );
}

class _TokensCard extends StatelessWidget {
  const _TokensCard({required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('tokens-$slug'),
      create: (_) => LoadCubit<List<Json>>(() async => asList(asJson(await api.get('/workspaces/$slug/tokens'))['data'])),
      child: BlocBuilder<LoadCubit<List<Json>>, Loaded<List<Json>>>(builder: (context, st) {
        final rows = st.data ?? [];
        return _Card(title: 'API tokens', children: [
          Text('For scripts and AI tools. A token acts as you, and the activity log names it.', style: Theme.of(context).textTheme.bodySmall),
          const SizedBox(height: 8),
          for (final t in rows)
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              leading: const Icon(Icons.key),
              title: Text('${t['name']}'),
              subtitle: Text('${t['scope']}${t['last_used_at'] != null ? ' · used ${ago(t['last_used_at'] as String?)}' : ' · never used'}'),
              trailing: TextButton(
                onPressed: () => guard(context, () async {
                  final load = context.read<LoadCubit<List<Json>>>();
                  await api.delete('/workspaces/$slug/tokens/${t['id']}');
                  await load.load(quiet: true);
                }),
                child: const Text('Revoke'),
              ),
            ),
          Align(
            alignment: Alignment.centerLeft,
            child: OutlinedButton.icon(
              icon: const Icon(Icons.add),
              label: const Text('New token'),
              onPressed: () => _create(context, slug),
            ),
          ),
        ]);
      }),
    );
  }

  Future<void> _create(BuildContext context, String slug) async {
    final name = TextEditingController();
    var scope = 'read_write';
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<List<Json>>>();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setState) => AlertDialog(
          title: const Text('New API token'),
          content: Column(mainAxisSize: MainAxisSize.min, children: [
            TextField(controller: name, autofocus: true, decoration: const InputDecoration(labelText: 'Name, e.g. claude')),
            const SizedBox(height: 12),
            DropdownButtonFormField<String>(
              initialValue: scope,
              decoration: const InputDecoration(labelText: 'Access'),
              items: const [
                DropdownMenuItem(value: 'read_write', child: Text('Read and write')),
                DropdownMenuItem(value: 'read', child: Text('Read only')),
              ],
              onChanged: (v) => setState(() => scope = v ?? 'read_write'),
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
    try {
      final r = asJson(await api.post('/workspaces/$slug/tokens', {'name': name.text.trim(), 'scope': scope}));
      await load.load(quiet: true);
      if (!context.mounted) return;
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('Copy your token now'),
          content: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('It is shown only once.'),
            const SizedBox(height: 8),
            SelectableText('${r['token']}', style: const TextStyle(fontFamily: 'monospace')),
          ]),
          actions: [
            TextButton(
              onPressed: () {
                Clipboard.setData(ClipboardData(text: '${r['token']}'));
                toast(ctx, 'Copied');
              },
              child: const Text('Copy'),
            ),
            FilledButton(onPressed: () => Navigator.pop(ctx), child: const Text('Done')),
          ],
        ),
      );
    } catch (e) {
      if (context.mounted) toast(context, e.toString());
    }
  }
}
