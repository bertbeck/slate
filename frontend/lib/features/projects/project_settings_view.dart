import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import 'data_actions.dart';
import 'project_cubit.dart';

/// Few settings on purpose: points scale, default sprint length, verification, intake link.
class ProjectSettingsView extends StatelessWidget {
  const ProjectSettingsView({super.key, required this.slug});
  final String slug;

  Future<void> _save(BuildContext context, Json patch) async {
    final api = context.read<ApiClient>();
    final cubit = context.read<ProjectCubit>();
    await guard(context, () async {
      await api.patch('/workspaces/$slug/projects/${cubit.keyRef}', patch);
      await cubit.load(quiet: true);
    });
  }

  @override
  Widget build(BuildContext context) {
    final st = context.watch<ProjectCubit>().state;
    final settings = asJson(st.project['settings']);
    final intake = asJson(st.project['intake']);
    final path = '${intake['path'] ?? ''}';
    final origin = Uri.base.hasAuthority ? Uri.base.origin : '';
    final link = intake['enabled'] == true ? '$origin$path' : '';
    return ListView(padding: const EdgeInsets.all(16), children: [
      Text('Project settings', style: Theme.of(context).textTheme.titleLarge),
      const SizedBox(height: 12),
      Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            DropdownButtonFormField<String>(
              initialValue: '${settings['points_scale'] ?? 'fibonacci'}',
              decoration: const InputDecoration(labelText: 'Points scale'),
              items: const [
                DropdownMenuItem(value: 'fibonacci', child: Text('Fibonacci (1, 2, 3, 5, 8, 13, 21)')),
                DropdownMenuItem(value: 'linear', child: Text('Linear (1–10)')),
                DropdownMenuItem(value: 'hours', child: Text('Hours (tickets sized 4 or 8)')),
                DropdownMenuItem(value: 'none', child: Text('No points (count items)')),
              ],
              onChanged: (v) => v == null ? null : _save(context, {'settings': {'points_scale': v}}),
            ),
            const SizedBox(height: 16),
            TextFormField(
              initialValue: '${settings['default_sprint_days'] ?? 14}',
              keyboardType: TextInputType.number,
              decoration: const InputDecoration(labelText: 'Default sprint length (days)'),
              onFieldSubmitted: (v) {
                final n = int.tryParse(v);
                if (n != null) _save(context, {'settings': {'default_sprint_days': n}});
              },
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('Require verification for bugs'),
              subtitle: const Text('A second person confirms a bug is really fixed.'),
              value: settings['verification_required'] == true,
              onChanged: (v) => _save(context, {'settings': {'verification_required': v}}),
            ),
          ]),
        ),
      ),
      const SizedBox(height: 12),
      Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('Import and export', style: Theme.of(context).textTheme.titleMedium),
            const SizedBox(height: 4),
            Text('Jira-compatible CSV, full JSON, or a readable PROJECT.md.', style: Theme.of(context).textTheme.bodySmall),
            const SizedBox(height: 12),
            Wrap(spacing: 8, runSpacing: 8, children: [
              FilledButton.icon(onPressed: () => showJiraImport(context, slug, st.key), icon: const Icon(Icons.upload_file), label: const Text('Import Jira CSV')),
              OutlinedButton(onPressed: () => exportProject(context, slug, st.key, 'csv'), child: const Text('Export CSV')),
              OutlinedButton(onPressed: () => exportProject(context, slug, st.key, 'json'), child: const Text('Export JSON')),
              OutlinedButton(onPressed: () => exportProject(context, slug, st.key, 'md'), child: const Text('Export Markdown')),
            ]),
          ]),
        ),
      ),
      const SizedBox(height: 12),
      Card(
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: const Text('Public suggestion form'),
              subtitle: const Text('Anyone with the link can send a suggestion or issue to your Inbox. No account needed.'),
              value: intake['enabled'] == true,
              onChanged: (v) async {
                final api = context.read<ApiClient>();
                final cubit = context.read<ProjectCubit>();
                await guard(context, () async {
                  await api.post('/workspaces/$slug/projects/${cubit.keyRef}/intake', {'enabled': v});
                  await cubit.load(quiet: true);
                });
              },
            ),
            if (link.isNotEmpty || path.isNotEmpty && intake['enabled'] == true)
              Row(children: [
                Expanded(child: SelectableText(link.isNotEmpty ? link : path)),
                IconButton(
                  icon: const Icon(Icons.copy, size: 18),
                  onPressed: () {
                    Clipboard.setData(ClipboardData(text: link.isNotEmpty ? link : path));
                    toast(context, 'Link copied');
                  },
                ),
              ]),
          ]),
        ),
      ),
    ]);
  }
}
