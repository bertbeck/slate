import 'package:flutter/material.dart';
import 'package:slate_sdk/slate_sdk.dart';

import 'format.dart';

/// The "Time" project tab: totals per member and per item.
class TimeProjectTab extends StatefulWidget {
  /// Creates the tab.
  const TimeProjectTab({super.key, required this.api, required this.projectKey, required this.isAdmin});

  /// Client for the plugin's routes.
  final PluginApi api;

  /// The project being shown.
  final String projectKey;

  /// Admins see everyone's time; members see their own.
  final bool isAdmin;

  @override
  State<TimeProjectTab> createState() => _TimeProjectTabState();
}

class _TimeProjectTabState extends State<TimeProjectTab> {
  Map<String, dynamic>? _data;
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final d = await widget.api.get('/projects/${widget.projectKey}/totals');
      if (mounted) {
        setState(() {
          _data = d;
          _error = null;
        });
      }
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_error != null) {
      return Center(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Text(_error!),
          const SizedBox(height: SlateTokens.sm),
          OutlinedButton(onPressed: _load, child: const Text('Try again')),
        ]),
      );
    }
    final d = _data;
    if (d == null) return const Center(child: CircularProgressIndicator());
    final total = jsonInt(d['total_seconds']);
    final members = [for (final m in (d['by_member'] as List? ?? const [])) if (m is Map) m];
    final items = (d['by_item'] as Map? ?? const {}).entries.toList()
      ..sort((a, b) => jsonInt(b.value).compareTo(jsonInt(a.value)));
    final everyone = d['scope'] == 'everyone';
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(padding: const EdgeInsets.all(SlateTokens.lg), children: [
        Card(
          shape: SlateTokens.cardShape(context),
          child: Padding(
            padding: const EdgeInsets.all(SlateTokens.lg),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(everyone ? 'Time on ${widget.projectKey}, everyone' : 'Your time on ${widget.projectKey}', style: SlateTokens.sectionTitle(context)),
              const SizedBox(height: SlateTokens.sm),
              Text(formatDuration(total), key: const Key('tt-project-total'), style: SlateTokens.figure(context)),
              if (!everyone)
                Text('Workspace admins can see everyone\'s time.', style: TextStyle(color: SlateTokens.muted(context), fontSize: 12)),
            ]),
          ),
        ),
        const SizedBox(height: SlateTokens.md),
        if (members.isEmpty)
          Padding(
            padding: const EdgeInsets.all(SlateTokens.xl),
            child: Text('No time tracked yet. Start a timer from any item\'s side panel.',
                textAlign: TextAlign.center, style: TextStyle(color: SlateTokens.muted(context))),
          )
        else ...[
          Text('By person', style: SlateTokens.sectionTitle(context)),
          for (final m in members)
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              title: Text('${m['user_name']}'),
              subtitle: total == 0 ? null : LinearProgressIndicator(value: jsonInt(m['seconds']) / total),
              trailing: Text(formatDuration(jsonInt(m['seconds']))),
            ),
          const SizedBox(height: SlateTokens.md),
          Text('By item', style: SlateTokens.sectionTitle(context)),
          for (final e in items)
            ListTile(
              dense: true,
              contentPadding: EdgeInsets.zero,
              title: Text('${e.key}'),
              trailing: Text(formatDuration(jsonInt(e.value))),
            ),
        ],
      ]),
    );
  }
}
