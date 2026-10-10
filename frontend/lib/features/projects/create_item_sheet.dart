import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/models.dart';
import '../../core/widgets.dart';
import '../workspace/workspace_cubit.dart';
import 'project_cubit.dart';

/// Full form for the rare case quick-add is not enough.
Future<void> showCreateItemSheet(BuildContext context, {String kind = 'task', String? sprintId}) {
  final pc = context.read<ProjectCubit>();
  final wc = context.read<WorkspaceCubit>();
  final slug = wc.slug;
  return showModalBottomSheet(
    context: context,
    isScrollControlled: true,
    showDragHandle: true,
    builder: (ctx) => MultiBlocProvider(
      providers: [BlocProvider.value(value: pc), BlocProvider.value(value: wc)],
      child: _CreateForm(kind: kind, sprintId: sprintId, slug: slug, parentContext: context),
    ),
  );
}

class _CreateForm extends StatefulWidget {
  const _CreateForm({required this.kind, required this.sprintId, required this.slug, required this.parentContext});
  final String kind;
  final String? sprintId;
  final String slug;
  final BuildContext parentContext;
  @override
  State<_CreateForm> createState() => _CreateFormState();
}

class _CreateFormState extends State<_CreateForm> {
  final _title = TextEditingController();
  final _desc = TextEditingController();
  late String _kind = widget.kind;
  String _priority = 'medium';
  String _severity = 's3';
  int? _points;
  String? _assignee;
  DateTime? _due;
  bool _busy = false;

  Future<void> _save() async {
    if (_title.text.trim().isEmpty) {
      toast(context, 'Give it a title.');
      return;
    }
    setState(() => _busy = true);
    Item? created;
    final ok = await guard(context, () async {
      created = await context.read<ProjectCubit>().create({
        'title': _title.text.trim(),
        'description': _desc.text,
        'kind': _kind,
        'priority': _priority,
        if (_kind == 'bug') 'severity': _severity,
        if (_points != null) 'points': _points,
        if (_assignee != null) 'assignee_id': _assignee,
        if (_due != null) 'due_date': isoDate(_due!),
        if (widget.sprintId != null) 'sprint_id': widget.sprintId,
      });
    });
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      Navigator.of(context).pop();
      if (created != null) widget.parentContext.go('/w/${widget.slug}/i/${created!.key}');
    }
  }

  @override
  Widget build(BuildContext context) {
    final members = context.read<WorkspaceCubit>().state.members;
    final ps = context.read<ProjectCubit>().state;
    final guest = context.read<WorkspaceCubit>().state.isGuest;
    final allowed = guest ? ['suggestion', 'issue'] : kinds;
    return Padding(
      padding: EdgeInsets.fromLTRB(16, 0, 16, MediaQuery.of(context).viewInsets.bottom + 16),
      child: SingleChildScrollView(
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Text('New item', style: Theme.of(context).textTheme.titleLarge),
          const SizedBox(height: 12),
          Wrap(spacing: 6, runSpacing: 6, children: [
            for (final k in allowed)
              ChoiceChip(
                avatar: Icon(kindIcon(k), size: 16, color: kindColor(k)),
                label: Text(kindLabel(k)),
                selected: _kind == k,
                onSelected: (_) => setState(() => _kind = k),
              ),
          ]),
          const SizedBox(height: 12),
          TextField(controller: _title, autofocus: true, decoration: const InputDecoration(labelText: 'Title')),
          const SizedBox(height: 12),
          TextField(controller: _desc, minLines: 3, maxLines: 8, decoration: const InputDecoration(labelText: 'Description (markdown)')),
          const SizedBox(height: 12),
          Wrap(spacing: 12, runSpacing: 12, children: [
            _drop<String>('Priority', _priority, priorities, (v) => setState(() => _priority = v ?? 'medium')),
            if (_kind == 'bug') _drop<String>('Severity', _severity, severities, (v) => setState(() => _severity = v ?? 's3')),
            if (ps.pointOptions.isNotEmpty && !guest)
              SizedBox(
                width: 120,
                child: DropdownButtonFormField<int?>(
                  initialValue: _points,
                  decoration: const InputDecoration(labelText: 'Points'),
                  items: [
                    const DropdownMenuItem<int?>(value: null, child: Text('—')),
                    for (final p in ps.pointOptions) DropdownMenuItem<int?>(value: p, child: Text('$p')),
                  ],
                  onChanged: (v) => setState(() => _points = v),
                ),
              ),
            if (!guest)
              SizedBox(
                width: 200,
                child: DropdownButtonFormField<String?>(
                  initialValue: _assignee,
                  decoration: const InputDecoration(labelText: 'Assignee'),
                  items: [
                    const DropdownMenuItem<String?>(value: null, child: Text('Unassigned')),
                    for (final m in members.where((m) => m['role'] != 'guest'))
                      DropdownMenuItem<String?>(value: '${m['user_id']}', child: Text('${m['name']}')),
                  ],
                  onChanged: (v) => setState(() => _assignee = v),
                ),
              ),
            OutlinedButton.icon(
              icon: const Icon(Icons.event_outlined),
              label: Text(_due == null ? 'Due date' : shortDate(isoDate(_due!))),
              onPressed: () async {
                final d = await showDatePicker(
                  context: context,
                  initialDate: _due ?? DateTime.now(),
                  firstDate: DateTime(2020),
                  lastDate: DateTime(2100),
                );
                if (d != null) setState(() => _due = d);
              },
            ),
          ]),
          const SizedBox(height: 16),
          FilledButton(onPressed: _busy ? null : _save, child: Text(_busy ? 'Saving…' : 'Create')),
        ]),
      ),
    );
  }

  Widget _drop<T>(String label, T value, List<T> options, ValueChanged<T?> onChanged) => SizedBox(
        width: 130,
        child: DropdownButtonFormField<T>(
          initialValue: value,
          decoration: InputDecoration(labelText: label),
          items: [for (final o in options) DropdownMenuItem<T>(value: o, child: Text('$o'))],
          onChanged: onChanged,
        ),
      );
}
