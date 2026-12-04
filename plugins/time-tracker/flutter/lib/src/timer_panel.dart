import 'dart:async';

import 'package:flutter/material.dart';
import 'package:slate_sdk/slate_sdk.dart';

import 'format.dart';

/// The "Time" section in the item side panel: start/stop and totals.
class TimerPanel extends StatefulWidget {
  /// Creates the panel.
  const TimerPanel({super.key, required this.api, required this.item, required this.canWrite, required this.isAdmin});

  /// Client for the plugin's routes.
  final PluginApi api;

  /// The item being shown.
  final SlateItemRef item;

  /// Whether the user may start timers (not a guest).
  final bool canWrite;

  /// Whether to show everyone's time.
  final bool isAdmin;

  @override
  State<TimerPanel> createState() => _TimerPanelState();
}

class _TimerPanelState extends State<TimerPanel> {
  Map<String, dynamic>? _data;
  String? _error;
  bool _busy = false;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(TimerPanel old) {
    super.didUpdateWidget(old);
    // Moving the item to Done stops timers on the server; refresh to show it.
    if (old.item.status != widget.item.status || old.item.key != widget.item.key) _load();
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  DateTime? get _startedAt {
    final run = _data?['running'];
    if (run is Map && run['started_at'] is String) return DateTime.tryParse(run['started_at'] as String);
    return null;
  }

  Future<void> _load() async {
    try {
      final d = await widget.api.get('/items/${widget.item.key}');
      if (!mounted) return;
      setState(() {
        _data = d;
        _error = null;
      });
      _syncTicker();
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    }
  }

  void _syncTicker() {
    _tick?.cancel();
    if (_startedAt != null) {
      _tick = Timer.periodic(const Duration(seconds: 1), (_) {
        if (mounted) setState(() {});
      });
    }
  }

  Future<void> _act(String action) async {
    setState(() => _busy = true);
    try {
      await widget.api.post('/items/${widget.item.key}/$action');
      await _load();
    } on SlateApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final started = _startedAt;
    final live = started == null ? 0 : DateTime.now().toUtc().difference(started.toUtc()).inSeconds;
    final mine = jsonInt(_data?['my_seconds']) + live;
    final total = jsonInt(_data?['total_seconds']) + live;
    final done = widget.item.status == 'done';
    final byMember = _data?['by_member'];
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: SlateTokens.sm),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text('Time', style: SlateTokens.sectionTitle(context)),
        const SizedBox(height: SlateTokens.sm),
        if (_data == null && _error == null)
          const LinearProgressIndicator()
        else ...[
          Row(children: [
            Expanded(child: Text(formatDuration(mine), key: const Key('tt-mine'), style: SlateTokens.figure(context))),
            if (widget.canWrite)
              started != null
                  ? FilledButton.tonalIcon(
                      key: const Key('tt-stop'),
                      onPressed: _busy ? null : () => _act('stop'),
                      icon: const Icon(Icons.stop),
                      label: const Text('Stop'),
                    )
                  : FilledButton.icon(
                      key: const Key('tt-start'),
                      onPressed: _busy || done ? null : () => _act('start'),
                      icon: const Icon(Icons.play_arrow),
                      label: const Text('Start'),
                    ),
          ]),
          const SizedBox(height: SlateTokens.xs),
          Text(
            started != null ? 'Timer running · total on this item ${formatDuration(total)}' : 'Your time · total on this item ${formatDuration(total)}',
            style: TextStyle(color: SlateTokens.muted(context), fontSize: 12),
          ),
          if (done && widget.canWrite)
            Text('Done items cannot be timed.', style: TextStyle(color: SlateTokens.muted(context), fontSize: 12)),
          if (widget.isAdmin && byMember is List && byMember.isNotEmpty) ...[
            const SizedBox(height: SlateTokens.sm),
            for (final m in byMember)
              if (m is Map)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 2),
                  child: Row(children: [
                    Expanded(child: Text('${m['user_name']}', overflow: TextOverflow.ellipsis)),
                    Text(formatDuration(jsonInt(m['seconds']))),
                  ]),
                ),
          ],
        ],
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: SlateTokens.xs),
            child: Text(_error!, style: TextStyle(color: Theme.of(context).colorScheme.error, fontSize: 12)),
          ),
      ]),
    );
  }
}
