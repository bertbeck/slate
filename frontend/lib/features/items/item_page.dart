import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:flutter_markdown/flutter_markdown.dart';
import 'package:go_router/go_router.dart';
import 'package:slate_sdk/slate_sdk.dart' show SlateItemRef;
import 'package:url_launcher/url_launcher.dart';

import '../../core/api_client.dart';
import '../../core/load_cubit.dart';
import '../../core/mention_field.dart';
import '../../core/models.dart';
import '../../core/plugins.dart';
import '../../core/widgets.dart';
import '../workspace/workspace_cubit.dart';

/// Full item view; the URL (/w/:ws/i/:key) is shareable.
class ItemPage extends StatelessWidget {
  const ItemPage({super.key, required this.slug, required this.itemKey});
  final String slug;
  final String itemKey;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    return BlocProvider(
      key: ValueKey('item-$slug-$itemKey'),
      create: (_) => LoadCubit<Json>(() async {
        final d = asJson(await api.get('/workspaces/$slug/items/$itemKey'));
        final pk = '${d['project_key']}';
        var sprints = <Json>[];
        try {
          sprints = asList(asJson(await api.get('/workspaces/$slug/projects/$pk/sprints', query: {'page_size': 100}))['data'])
              .where((s) => s['state'] != 'closed')
              .toList();
        } catch (_) {}
        return {'item': d, 'sprints': sprints};
      }),
      child: _ItemBody(slug: slug, itemKey: itemKey),
    );
  }
}

class _ItemBody extends StatefulWidget {
  const _ItemBody({required this.slug, required this.itemKey});
  final String slug;
  final String itemKey;
  @override
  State<_ItemBody> createState() => _ItemBodyState();
}

class _ItemBodyState extends State<_ItemBody> {
  final _comment = TextEditingController();
  final _child = TextEditingController();
  bool _editDesc = false;
  final _desc = TextEditingController();
  bool _busy = false;

  String get _base => '/workspaces/${widget.slug}/items/${widget.itemKey}';

  Future<void> _patch(Json patch) async {
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<Json>>();
    await guard(context, () async {
      await api.patch(_base, patch);
      await load.load(quiet: true);
    });
  }

  Future<void> _post(String suffix, [Json? body]) async {
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<Json>>();
    await guard(context, () async {
      await api.post('$_base$suffix', body);
      await load.load(quiet: true);
    });
  }

  Future<void> _addComment() async {
    if (_comment.text.trim().isEmpty) return;
    final text = _comment.text.trim();
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<Json>>();
    final ok = await guard(context, () async {
      await api.post('$_base/comments', {'body': text});
      await load.load(quiet: true);
    });
    if (ok) _comment.clear();
  }

  Future<void> _addChild(Json item) async {
    final t = _child.text.trim();
    if (t.isEmpty) return;
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<Json>>();
    final ok = await guard(context, () async {
      await api.post('/workspaces/${widget.slug}/projects/${item['project_key']}/items', {'title': t, 'parent_key': item['key']});
      await load.load(quiet: true);
    });
    if (ok) _child.clear();
  }

  Future<void> _upload() async {
    final res = await FilePicker.platform.pickFiles(withData: true);
    if (res == null || res.files.isEmpty || res.files.first.bytes == null) return;
    final f = res.files.first;
    final api = context.read<ApiClient>();
    final load = context.read<LoadCubit<Json>>();
    setState(() => _busy = true);
    await guard(context, () async {
      await api.upload('$_base/attachments', f.name, f.bytes!);
      await load.load(quiet: true);
    });
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _editTitle(String current) async {
    final c = TextEditingController(text: current);
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Title'),
        content: TextField(controller: c, autofocus: true, maxLines: null),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Save')),
        ],
      ),
    );
    if (ok == true && c.text.trim().isNotEmpty) await _patch({'title': c.text.trim()});
  }

  Future<void> _editLabels(List<String> current) async {
    final c = TextEditingController(text: current.join(', '));
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Labels'),
        content: TextField(controller: c, autofocus: true, decoration: const InputDecoration(helperText: 'Comma separated')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Save')),
        ],
      ),
    );
    if (ok == true) {
      await _patch({'labels': c.text.split(',').map((e) => e.trim()).where((e) => e.isNotEmpty).toList()});
    }
  }

  Future<void> _block(Item it) async {
    if (it.blocked) {
      await _patch({'blocked': false, 'blocked_reason': ''});
      return;
    }
    final c = TextEditingController();
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Blocked by what?'),
        content: TextField(controller: c, autofocus: true, decoration: const InputDecoration(labelText: 'Reason')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Mark blocked')),
        ],
      ),
    );
    if (ok == true) await _patch({'blocked': true, 'blocked_reason': c.text.trim()});
  }

  Future<void> _delete(Item it) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('Delete ${it.key}?'),
        content: const Text('This removes the item, its comments and attachments. It cannot be undone.'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Cancel')),
          FilledButton(onPressed: () => Navigator.pop(ctx, true), child: const Text('Delete')),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    final api = context.read<ApiClient>();
    final slug = widget.slug;
    final back = '/w/$slug/p/${it.projectKey}/board';
    final done = await guard(context, () async => api.delete(_base));
    if (done && mounted) context.go(back);
  }

  @override
  Widget build(BuildContext context) {
    final ws = context.watch<WorkspaceCubit>().state;
    return BlocBuilder<LoadCubit<Json>, Loaded<Json>>(builder: (context, st) {
      final data = st.data;
      if (data == null) {
        return Scaffold(
          appBar: AppBar(leading: BackButton(onPressed: () => _back(context, null))),
          body: st.error != null ? ErrorView(message: st.error!, onRetry: () => context.read<LoadCubit<Json>>().load()) : const LoadingView(),
        );
      }
      final j = asJson(data['item']);
      final it = Item(j);
      final sprints = asList(data['sprints']);
      final canWrite = ws.canWrite;
      final cs = Theme.of(context).colorScheme;
      final children = asItems(j['children']);
      final comments = asList(j['comments']);
      final attachments = asList(j['attachments']);
      final activity = asList(j['activity']);
      final members = ws.members.where((m) => m['role'] != 'guest').toList();
      final pc = asJson(ws.projects.firstWhere((p) => p['key'] == it.projectKey, orElse: () => <String, dynamic>{}));
      final scale = '${asJson(pc['settings'])['points_scale'] ?? 'fibonacci'}';
      final pointOptions = scale == 'fibonacci' ? [1, 2, 3, 5, 8, 13, 21] : scale == 'linear' ? [for (var i = 1; i <= 10; i++) i] : scale == 'hours' ? [4, 8] : <int>[];
      final pluginPanels = pluginItemPanels(
          context, widget.slug, ws, SlateItemRef(key: it.key, projectKey: it.projectKey, title: it.title, status: it.status));
      final props = Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        _props(context, it, canWrite, members, sprints, pointOptions),
        for (final w in pluginPanels) ...[const Divider(height: 24), w],
      ]);
      final main = _main(context, it, j, canWrite, children, comments, attachments, activity);
      return Scaffold(
        appBar: AppBar(
          leading: BackButton(onPressed: () => _back(context, it)),
          title: Row(children: [KindChip(it.kind), const SizedBox(width: 10), Text(it.key)]),
          actions: [
            if (it.kind == 'suggestion' || it.kind == 'issue' || it.votes > 0)
              TextButton.icon(
                icon: Icon(j['has_voted'] == true ? Icons.thumb_up : Icons.thumb_up_alt_outlined, size: 18),
                label: Text('${it.votes}'),
                onPressed: () async {
                  final api = context.read<ApiClient>();
                  final load = context.read<LoadCubit<Json>>();
                  await guard(context, () async {
                    j['has_voted'] == true ? await api.delete('$_base/vote') : await api.post('$_base/vote');
                    await load.load(quiet: true);
                  });
                },
              ),
            IconButton(
              tooltip: j['watching'] == true ? 'Stop watching' : 'Watch',
              icon: Icon(j['watching'] == true ? Icons.visibility : Icons.visibility_outlined),
              onPressed: () async {
                final api = context.read<ApiClient>();
                final load = context.read<LoadCubit<Json>>();
                await guard(context, () async {
                  j['watching'] == true ? await api.delete('$_base/watch') : await api.post('$_base/watch');
                  await load.load(quiet: true);
                });
              },
            ),
            if (canWrite)
              PopupMenuButton<String>(
                onSelected: (v) {
                  if (v == 'delete') _delete(it);
                  if (v == 'block') _block(it);
                },
                itemBuilder: (_) => [
                  PopupMenuItem(value: 'block', child: Text(it.blocked ? 'Clear blocked' : 'Mark blocked…')),
                  const PopupMenuItem(value: 'delete', child: Text('Delete…')),
                ],
              ),
          ],
        ),
        body: LayoutBuilder(builder: (context, c) {
          if (c.maxWidth > 900) {
            return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Expanded(child: SingleChildScrollView(padding: const EdgeInsets.all(24), child: main)),
              VerticalDivider(width: 1, color: cs.outlineVariant),
              SizedBox(width: 320, child: SingleChildScrollView(padding: const EdgeInsets.all(16), child: props)),
            ]);
          }
          return SingleChildScrollView(
            padding: const EdgeInsets.all(16),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [props, const Divider(height: 32), main]),
          );
        }),
      );
    });
  }

  void _back(BuildContext context, Item? it) {
    if (context.canPop()) {
      context.pop();
    } else if (it != null) {
      context.go('/w/${widget.slug}/p/${it.projectKey}/board');
    } else {
      context.go('/w/${widget.slug}');
    }
  }

  Widget _prop(String label, Widget child) => Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(children: [
          SizedBox(width: 92, child: Text(label, style: TextStyle(color: Theme.of(context).colorScheme.outline, fontSize: 13))),
          Expanded(child: Align(alignment: Alignment.centerLeft, child: child)),
        ]),
      );

  Widget _props(BuildContext context, Item it, bool canWrite, List<Json> members, List<Json> sprints, List<int> pointOptions) {
    Widget menu<T>(String text, List<PopupMenuEntry<T>> entries, ValueChanged<T> onSel) => canWrite
        ? PopupMenuButton<T>(onSelected: onSel, itemBuilder: (_) => entries, child: Padding(padding: const EdgeInsets.symmetric(vertical: 4), child: Text(text)))
        : Text(text);
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      _prop('Status', menu<String>(statusLabel(it.status), [for (final s in statuses) PopupMenuItem(value: s, child: Text(statusLabel(s)))], (s) => _post('/move', {'status': s}))),
      _prop('Kind', menu<String>(kindLabel(it.kind), [for (final k in kinds) PopupMenuItem(value: k, child: Row(children: [KindChip(k)]))], (k) => _patch({'kind': k}))),
      _prop('Priority', menu<String>(it.priority, [for (final p in priorities) PopupMenuItem(value: p, child: Text(p))], (p) => _patch({'priority': p}))),
      if (it.kind == 'bug' || it.kind == 'deficiency')
        _prop('Severity', menu<String>(it.severity.isEmpty ? '—' : it.severity.toUpperCase(), [for (final s in severities) PopupMenuItem(value: s, child: Text(s.toUpperCase()))], (s) => _patch({'severity': s}))),
      _prop(
        'Assignee',
        menu<String>(
          it.assignee?.name ?? 'Unassigned',
          [
            const PopupMenuItem(value: '', child: Text('Unassigned')),
            for (final m in members) PopupMenuItem(value: '${m['user_id']}', child: Text('${m['name']}')),
          ],
          (u) => _patch({'assignee_id': u.isEmpty ? null : u}),
        ),
      ),
      if (pointOptions.isNotEmpty)
        _prop('Points', menu<int>(it.points?.toString() ?? '—', [const PopupMenuItem(value: 0, child: Text('No estimate')), for (final p in pointOptions) PopupMenuItem(value: p, child: Text('$p'))], (p) => _patch({'points': p == 0 ? null : p}))),
      _prop(
        'Sprint',
        menu<String>(
          it.sprintName.isEmpty ? 'None' : it.sprintName,
          [
            const PopupMenuItem(value: '', child: Text('None (backlog)')),
            for (final s in sprints) PopupMenuItem(value: '${s['id']}', child: Text('${s['name']} (${s['state']})')),
          ],
          (s) => _patch({'sprint_id': s.isEmpty ? null : s}),
        ),
      ),
      _prop(
        'Due',
        InkWell(
          onTap: !canWrite
              ? null
              : () async {
                  final d = await showDatePicker(
                    context: context,
                    initialDate: DateTime.tryParse(it.dueDate ?? '') ?? DateTime.now(),
                    firstDate: DateTime(2020),
                    lastDate: DateTime(2100),
                  );
                  if (d != null) _patch({'due_date': isoDate(d)});
                },
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: Text(it.dueDate == null ? '—' : shortDate(it.dueDate), style: TextStyle(color: it.overdue ? Colors.red : null)),
          ),
        ),
      ),
      _prop(
        'Labels',
        InkWell(
          onTap: canWrite ? () => _editLabels(it.labels) : null,
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: it.labels.isEmpty ? const Text('—') : Wrap(spacing: 4, children: [for (final l in it.labels) SmallChip(l)]),
          ),
        ),
      ),
      if (it.reporter != null) _prop('Reporter', Row(mainAxisSize: MainAxisSize.min, children: [Avatar(it.reporter, size: 20), const SizedBox(width: 6), Text(it.reporter!.name)])),
      if (it.blocked)
        Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Row(children: [
            const Icon(Icons.block, color: Colors.red, size: 18),
            const SizedBox(width: 6),
            Expanded(child: Text('Blocked${it.blockedReason.isEmpty ? '' : ': ${it.blockedReason}'}', style: const TextStyle(color: Colors.red))),
          ]),
        ),
      if (it.needsVerification)
        Padding(
          padding: const EdgeInsets.only(top: 12),
          child: it.verified
              ? Row(children: [
                  const Icon(Icons.verified, color: Colors.green, size: 18),
                  const SizedBox(width: 6),
                  Text('Verified by ${asJson(it.j['verified_by'])['name'] ?? ''}'),
                ])
              : it.status == 'done' && canWrite
                  ? FilledButton.icon(
                      icon: const Icon(Icons.verified_outlined),
                      label: const Text('Verify fix'),
                      onPressed: () => _post('/verify'),
                    )
                  : const Row(children: [Icon(Icons.shield_outlined, size: 18), SizedBox(width: 6), Text('Needs verification when done')]),
        ),
      if (it.triage != 'none')
        Padding(
          padding: const EdgeInsets.only(top: 12),
          child: SmallChip('Inbox: ${it.triage}${'${it.j['triage_reason'] ?? ''}'.isEmpty ? '' : ' — ${it.j['triage_reason']}'}'),
        ),
    ]);
  }

  Widget _main(BuildContext context, Item it, Json j, bool canWrite, List<Item> children, List<Json> comments, List<Json> attachments, List<Json> activity) {
    final t = Theme.of(context);
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      InkWell(
        onTap: canWrite ? () => _editTitle(it.title) : null,
        child: Text(it.title, style: t.textTheme.headlineSmall?.copyWith(fontWeight: FontWeight.w700)),
      ),
      if (it.parentKey.isNotEmpty)
        Padding(
          padding: const EdgeInsets.only(top: 4),
          child: TextButton.icon(
            style: TextButton.styleFrom(padding: EdgeInsets.zero),
            icon: const Icon(Icons.subdirectory_arrow_left, size: 16),
            label: Text('Part of ${it.parentKey}'),
            onPressed: () => context.go('/w/${widget.slug}/i/${it.parentKey}'),
          ),
        ),
      if (it.progress != null && it.childCount > 0) ...[const SizedBox(height: 12), ProgressLine(it.progress)],
      const SizedBox(height: 16),
      Row(children: [
        Text('Description', style: t.textTheme.titleSmall),
        const Spacer(),
        if (canWrite)
          TextButton(
            onPressed: () async {
              if (_editDesc) {
                await _patch({'description': _desc.text});
                setState(() => _editDesc = false);
              } else {
                _desc.text = it.description;
                setState(() => _editDesc = true);
              }
            },
            child: Text(_editDesc ? 'Save' : 'Edit'),
          ),
      ]),
      if (_editDesc)
        MentionField(
          controller: _desc,
          members: ws(context).members,
          minLines: 5,
          maxLines: 20,
          decoration: const InputDecoration(hintText: 'Markdown supported · type @ to mention someone'),
        )
      else if (it.description.trim().isEmpty)
        Text(canWrite ? 'No description. Click Edit to add one.' : 'No description.', style: TextStyle(color: t.colorScheme.outline))
      else
        MarkdownBody(
          data: it.description,
          selectable: true,
          onTapLink: (text, href, title) {
            if (href != null) launchUrl(Uri.parse(href));
          },
        ),
      const SizedBox(height: 24),
      Text(it.kind == 'goal' ? 'Items toward this goal' : 'Sub-items', style: t.textTheme.titleSmall),
      const SizedBox(height: 6),
      for (final c in children)
        ListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          leading: Icon(c.status == 'done' ? Icons.check_circle : Icons.radio_button_unchecked, color: c.status == 'done' ? Colors.green : null, size: 20),
          title: Text(c.title, style: TextStyle(decoration: c.status == 'done' ? TextDecoration.lineThrough : null)),
          subtitle: Text('${c.key} · ${statusLabel(c.status)}'),
          trailing: Row(mainAxisSize: MainAxisSize.min, children: [PointsBadge(c.points), const SizedBox(width: 6), Avatar(c.assignee, size: 20)]),
          onTap: () => context.go('/w/${widget.slug}/i/${c.key}'),
        ),
      if (canWrite && it.parentKey.isEmpty)
        TextField(
          controller: _child,
          decoration: const InputDecoration(hintText: 'Add a sub-item…', prefixIcon: Icon(Icons.add)),
          onSubmitted: (_) => _addChild(j),
        ),
      const SizedBox(height: 24),
      Row(children: [
        Text('Attachments', style: t.textTheme.titleSmall),
        const Spacer(),
        if (canWrite)
          TextButton.icon(onPressed: _busy ? null : _upload, icon: const Icon(Icons.attach_file, size: 18), label: Text(_busy ? 'Uploading…' : 'Add file')),
      ]),
      if (attachments.isEmpty) Text('None.', style: TextStyle(color: t.colorScheme.outline)),
      for (final a in attachments)
        ListTile(
          dense: true,
          contentPadding: EdgeInsets.zero,
          leading: Icon('${a['mime']}'.startsWith('image/') ? Icons.image_outlined : Icons.description_outlined),
          title: Text('${a['name']}'),
          subtitle: Text('${((a['size'] as num?) ?? 0) ~/ 1024} KB'),
          onTap: () => launchUrl(Uri.parse(context.read<ApiClient>().absolute('${a['url']}'))),
        ),
      const SizedBox(height: 24),
      Text('Comments', style: t.textTheme.titleSmall),
      const SizedBox(height: 6),
      for (final c in comments)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Avatar(Person.from(c['author']) ?? Person('', '${c['author_name']}', ''), size: 28),
            const SizedBox(width: 10),
            Expanded(
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Text('${c['author_name']} · ${ago(c['created_at'] as String?)}', style: t.textTheme.bodySmall),
                const SizedBox(height: 2),
                MarkdownBody(data: '${c['body']}', selectable: true),
              ]),
            ),
          ]),
        ),
      if (ws(context).canWrite || ws(context).role == 'guest')
        Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(
            child: MentionField(
              controller: _comment,
              members: ws(context).members,
              decoration: const InputDecoration(hintText: 'Write a comment… type @ to mention someone'),
            ),
          ),
          const SizedBox(width: 8),
          FilledButton(onPressed: _addComment, child: const Text('Send')),
        ]),
      const SizedBox(height: 24),
      ExpansionTile(
        tilePadding: EdgeInsets.zero,
        title: Text('Activity (${activity.length})', style: t.textTheme.titleSmall),
        children: [
          for (final a in activity)
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              title: Text(_activityText(a)),
              trailing: Text(ago(a['created_at'] as String?), style: t.textTheme.bodySmall),
            ),
        ],
      ),
    ]);
  }

  WorkspaceState ws(BuildContext context) => context.read<WorkspaceCubit>().state;

  String _activityText(Json a) {
    final who = '${a['actor']}';
    final field = '${a['field']}';
    if (field.isEmpty) return '$who ${a['action']}';
    return '$who changed $field: ${a['old'] ?? '—'} → ${a['new'] ?? '—'}';
  }
}
