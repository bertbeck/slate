import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../../core/mountains.dart';
import '../workspace/shell.dart';

/// Month view of items by due date.
class CalendarPage extends StatefulWidget {
  const CalendarPage({super.key, required this.slug});
  final String slug;
  @override
  State<CalendarPage> createState() => _CalendarPageState();
}

class _CalendarPageState extends State<CalendarPage> {
  late DateTime _month = DateTime(DateTime.now().year, DateTime.now().month);
  List<Item> _items = [];
  List<Json> _sprints = [];
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() => _loading = true);
    try {
      final from = _month;
      final to = DateTime(_month.year, _month.month + 1, 0);
      final r = asJson(await context.read<ApiClient>().get('/workspaces/${widget.slug}/calendar', query: {'from': isoDate(from), 'to': isoDate(to)}));
      if (!mounted) return;
      setState(() {
        _items = asItems(r['items']);
        _sprints = asList(r['sprints']);
        _error = null;
      });
    } catch (e) {
      if (mounted) setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _shift(int delta) {
    setState(() => _month = DateTime(_month.year, _month.month + delta));
    _load();
  }

  @override
  Widget build(BuildContext context) {
    const names = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
    final first = _month;
    final days = DateTime(_month.year, _month.month + 1, 0).day;
    final lead = (first.weekday + 6) % 7; // Monday first
    final cs = Theme.of(context).colorScheme;
    return Scaffold(
      appBar: SlateAppBar(
        leading: const MenuButton(),
                title: 'Calendar',
        actions: [
          Text('${names[_month.month - 1]} ${_month.year}', style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w600, shadows: [Shadow(color: Color(0x8C14122B), blurRadius: 3, offset: Offset(0, 1))])),
          IconButton(icon: const Icon(Icons.chevron_left), onPressed: () => _shift(-1)),
          IconButton(icon: const Icon(Icons.chevron_right), onPressed: () => _shift(1)),
        ],
      ),
      body: _error != null
          ? ErrorView(message: _error!, onRetry: _load)
          : Column(children: [
              if (_loading) const LinearProgressIndicator(minHeight: 2),
              if (_sprints.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                  child: Wrap(spacing: 8, children: [
                    for (final s in _sprints)
                      SmallChip('${s['project_key'] ?? ''} ${s['name']}: ${shortDate(s['start_date'])}–${shortDate(s['end_date'])}', icon: Icons.timelapse),
                  ]),
                ),
              Padding(
                padding: const EdgeInsets.fromLTRB(8, 8, 8, 0),
                child: Row(children: [for (final d in ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']) Expanded(child: Center(child: Text(d, style: Theme.of(context).textTheme.bodySmall)))]),
              ),
              Expanded(
                child: GridView.count(
                  crossAxisCount: 7,
                  padding: const EdgeInsets.all(8),
                  childAspectRatio: MediaQuery.of(context).size.width > 700 ? 1.2 : 0.6,
                  children: [
                    for (var i = 0; i < lead; i++) const SizedBox.shrink(),
                    for (var d = 1; d <= days; d++)
                      Builder(builder: (context) {
                        final iso = isoDate(DateTime(_month.year, _month.month, d));
                        final todays = _items.where((x) => x.dueDate == iso).toList();
                        final isToday = iso == isoDate(DateTime.now());
                        return Container(
                          margin: const EdgeInsets.all(1),
                          padding: const EdgeInsets.all(4),
                          decoration: BoxDecoration(
                            border: Border.all(color: isToday ? cs.primary : cs.outlineVariant),
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                            Text('$d', style: TextStyle(fontWeight: isToday ? FontWeight.w800 : null, fontSize: 12)),
                            Expanded(
                              child: ListView(padding: EdgeInsets.zero, children: [
                                for (final it in todays.take(4))
                                  InkWell(
                                    onTap: () => context.go('/w/${widget.slug}/i/${it.key}'),
                                    child: Container(
                                      margin: const EdgeInsets.only(top: 2),
                                      padding: const EdgeInsets.symmetric(horizontal: 3, vertical: 1),
                                      decoration: BoxDecoration(color: kindColor(it.kind).withValues(alpha: 0.15), borderRadius: BorderRadius.circular(3)),
                                      child: Text(it.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 10)),
                                    ),
                                  ),
                                if (todays.length > 4) Text('+${todays.length - 4} more', style: const TextStyle(fontSize: 10)),
                              ]),
                            ),
                          ]),
                        );
                      }),
                  ],
                ),
              ),
            ]),
    );
  }
}
