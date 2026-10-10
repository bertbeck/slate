import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../workspace/shell.dart';

class SearchPage extends StatefulWidget {
  const SearchPage({super.key, required this.slug});
  final String slug;
  @override
  State<SearchPage> createState() => _SearchPageState();
}

class _SearchPageState extends State<SearchPage> {
  final _c = TextEditingController();
  Timer? _t;
  List<Item>? _results;
  bool _loading = false;

  void _changed(String v) {
    _t?.cancel();
    if (v.trim().isEmpty) {
      setState(() => _results = null);
      return;
    }
    _t = Timer(const Duration(milliseconds: 250), () async {
      setState(() => _loading = true);
      try {
        final r = await context.read<ApiClient>().get('/workspaces/${widget.slug}/search', query: {'q': v});
        if (mounted && _c.text == v) setState(() => _results = asItems(asJson(r)['data']));
      } catch (_) {
      } finally {
        if (mounted) setState(() => _loading = false);
      }
    });
  }

  @override
  void dispose() {
    _t?.cancel();
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: SlateAppBar(leading: const MenuButton(), title: 'Search'),
      body: Constrained(
        maxWidth: 760,
        child: Column(children: [
          TextField(
            controller: _c,
            autofocus: true,
            onChanged: _changed,
            decoration: const InputDecoration(hintText: 'Search titles, descriptions and keys…', prefixIcon: Icon(Icons.search)),
          ),
          if (_loading) const Padding(padding: EdgeInsets.only(top: 8), child: LinearProgressIndicator(minHeight: 2)),
          Expanded(
            child: _results == null
                ? const EmptyView(icon: Icons.search, text: 'Type to search every project you can see.')
                : _results!.isEmpty
                    ? const EmptyView(icon: Icons.search_off, text: 'No matches.')
                    : ListView.separated(
                        itemCount: _results!.length,
                        separatorBuilder: (_, __) => const Divider(),
                        itemBuilder: (context, i) {
                          final it = _results![i];
                          return ListTile(
                            dense: true,
                            leading: KindChip(it.kind, compact: true),
                            title: Text(it.title, maxLines: 1, overflow: TextOverflow.ellipsis),
                            subtitle: Text('${it.key} · ${statusLabel(it.status)}'),
                            trailing: Avatar(it.assignee, size: 22),
                            onTap: () => context.go('/w/${widget.slug}/i/${it.key}'),
                          );
                        },
                      ),
          ),
        ]),
      ),
    );
  }
}
