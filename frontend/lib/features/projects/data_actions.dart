import 'dart:typed_data';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import 'project_cubit.dart';

/// Downloads an export (csv | json | md) through the platform save dialog.
Future<void> exportProject(BuildContext context, String slug, String key, String fmt) async {
  final api = context.read<ApiClient>();
  await guard(context, () async {
    final bytes = await api.getBytes('/workspaces/$slug/projects/$key/export.$fmt');
    final saved = await FilePicker.platform.saveFile(
      dialogTitle: 'Save export',
      fileName: '$key-export.$fmt',
      bytes: Uint8List.fromList(bytes),
    );
    if (saved != null && context.mounted) toast(context, 'Export saved');
  });
}

/// Upload → dry-run report → confirm → result.
Future<void> showJiraImport(BuildContext context, String slug, String key) async {
  final api = context.read<ApiClient>();
  final project = context.read<ProjectCubit>();
  await showDialog<void>(
    context: context,
    builder: (ctx) => _ImportDialog(api: api, slug: slug, projectKey: key, onDone: () => project.load(quiet: true)),
  );
}

class _ImportDialog extends StatefulWidget {
  const _ImportDialog({required this.api, required this.slug, required this.projectKey, required this.onDone});
  final ApiClient api;
  final String slug;
  final String projectKey;
  final Future<void> Function() onDone;
  @override
  State<_ImportDialog> createState() => _ImportDialogState();
}

class _ImportDialogState extends State<_ImportDialog> {
  String? _name;
  List<int>? _bytes;
  Json? _report;
  bool _busy = false;
  bool _finished = false;
  String? _error;

  String get _path => '/workspaces/${widget.slug}/projects/${widget.projectKey}/import';

  Future<void> _pick() async {
    final r = await FilePicker.platform.pickFiles(type: FileType.custom, allowedExtensions: ['csv'], withData: true);
    if (r == null || r.files.isEmpty || r.files.first.bytes == null) return;
    setState(() {
      _name = r.files.first.name;
      _bytes = r.files.first.bytes!;
      _report = null;
      _error = null;
      _busy = true;
    });
    await _run(true);
  }

  Future<void> _run(bool dry) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final r = await widget.api.postForm(_path, {'dry_run': dry ? 'true' : 'false'}, _name!, _bytes!);
      setState(() {
        _report = asJson(r);
        _finished = !dry;
      });
      if (!dry) await widget.onDone();
    } catch (e) {
      setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  List<Widget> _reportWidgets() {
    final r = _report!;
    final c = asJson(r['counts']);
    final errors = asList(r['errors']);
    Widget list(String title, dynamic v, {String? hint}) {
      final l = (v as List? ?? []);
      if (l.isEmpty) return const SizedBox.shrink();
      return Padding(
        padding: const EdgeInsets.only(top: 10),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(title, style: const TextStyle(fontWeight: FontWeight.w700)),
          Text(l.join(', ')),
          if (hint != null) Text(hint, style: Theme.of(context).textTheme.bodySmall),
        ]),
      );
    }

    return [
      if (_finished)
        Text('Done. ${c['created'] ?? 0} created, ${c['updated'] ?? 0} updated, ${c['linked'] ?? 0} linked to parents, ${c['sprints_created'] ?? 0} sprints.',
            style: const TextStyle(fontWeight: FontWeight.w700))
      else
        Text('${r['rows']} rows found: ${c['kind_goal'] ?? 0} goals, ${c['kind_bug'] ?? 0} bugs, ${c['kind_feature'] ?? 0} features, ${c['kind_task'] ?? 0} tasks, ${c['sprints'] ?? 0} sprints, ${c['comments'] ?? 0} comments.'),
      list('People not found in this workspace', r['unmatched_users'], hint: 'Their items will be unassigned. Invite them first if you want matches.'),
      list('Statuses Slate did not recognise', r['unknown_statuses'], hint: 'They become "To do".'),
      list('Issue types Slate did not recognise', r['unknown_types'], hint: 'They become tasks.'),
      if (errors.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 10),
          child: Text('${errors.length} rows had problems: ${errors.take(3).map((e) => 'row ${e['row']}: ${e['message']}').join('; ')}'),
        ),
    ];
  }

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: const Text('Import from Jira'),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('In Jira: Filters → export → CSV (all fields). Importing the same file again updates items instead of duplicating them.'),
            const SizedBox(height: 12),
            OutlinedButton.icon(
              onPressed: _busy || _finished ? null : _pick,
              icon: const Icon(Icons.upload_file),
              label: Text(_name ?? 'Choose CSV file'),
            ),
            if (_busy) const Padding(padding: EdgeInsets.only(top: 12), child: LinearProgressIndicator()),
            if (_error != null) Padding(padding: const EdgeInsets.only(top: 10), child: Text(_error!, style: const TextStyle(color: Colors.red))),
            if (_report != null) ..._reportWidgets(),
          ]),
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: Text(_finished ? 'Close' : 'Cancel')),
        if (_report != null && !_finished)
          FilledButton(onPressed: _busy ? null : () => _run(false), child: const Text('Import now')),
      ],
    );
  }
}
