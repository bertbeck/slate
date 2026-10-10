import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/inspiration.dart';
import '../../core/mountains.dart';
import '../../core/load_cubit.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../auth/auth_cubit.dart';
import '../workspace/shell.dart';

class MyWorkPage extends StatelessWidget {
  const MyWorkPage({super.key, required this.slug});
  final String slug;

  @override
  Widget build(BuildContext context) {
    final api = context.read<ApiClient>();
    final name = context.read<AuthCubit>().state.name.split(' ').first;
    return BlocProvider(
      key: ValueKey('mywork-$slug'),
      create: (_) => LoadCubit<Json>(() async => asJson(await api.get('/workspaces/$slug/my-work'))),
      child: BlocBuilder<LoadCubit<Json>, Loaded<Json>>(builder: (context, st) {
        final d = st.data;
        return Scaffold(
          appBar: AppBar(
            leading: const MenuButton(),
            automaticallyImplyLeading: false,
            title: Text(name.isEmpty ? 'My Work' : 'Hi, $name'),
            actions: [IconButton(icon: const Icon(Icons.refresh), onPressed: () => context.read<LoadCubit<Json>>().load(quiet: true))],
          ),
          body: d == null
              ? (st.error != null ? ErrorView(message: st.error!, onRetry: () => context.read<LoadCubit<Json>>().load()) : const LoadingView())
              : _Body(slug: slug, d: d),
        );
      }),
    );
  }
}

class _Body extends StatelessWidget {
  const _Body({required this.slug, required this.d});
  final String slug;
  final Json d;

  @override
  Widget build(BuildContext context) {
    final overdue = asItems(d['overdue']);
    final urgent = asItems(d['urgent']);
    final blocked = asItems(d['blocked']);
    final doing = asItems(d['in_progress']);
    final next = asItems(d['next_up']);
    final waiting = asItems(d['waiting_on_me']);
    final inbox = (d['inbox_count'] as num?)?.toInt() ?? 0;
    final mentions = (d['unread_mentions'] as num?)?.toInt() ?? 0;
    final empty = overdue.isEmpty && blocked.isEmpty && doing.isEmpty && next.isEmpty && waiting.isEmpty;
    return Constrained(
      maxWidth: 820,
      child: ListView(children: [
        _Hero(slug: slug, goals: asList(d['inspiration'])),
        const SizedBox(height: 16),
        Wrap(spacing: 10, runSpacing: 10, children: [
          _Tile(label: 'Urgent', value: urgent.length, bg: const Color(0xFFF7E1E4), fg: const Color(0xFF7A1F2B), solid: urgent.isNotEmpty),
          _Tile(label: 'Overdue', value: overdue.length, bg: const Color(0xFFFBE3E1), fg: const Color(0xFFB3261E)),
          _Tile(label: 'Blocked', value: blocked.length, bg: const Color(0xFFFDEFD3), fg: const Color(0xFF8A5A0B)),
          _Tile(label: 'In progress', value: doing.length, bg: const Color(0xFFDCEBFB), fg: const Color(0xFF1F5F95)),
          _Tile(label: 'Waiting on me', value: waiting.length, bg: const Color(0xFFE6E9F8), fg: const Color(0xFF3E3C86)),
          if (mentions > 0) _Tile(label: 'Mentions', value: mentions, bg: const Color(0xFFFFF1D6), fg: const Color(0xFF8A4B12), onTap: () => context.go('/w/$slug/notifications')),
        ]),
        const SizedBox(height: 16),
        _Urgent(slug: slug, items: asItems(d['urgent'])),
        _WeekGoals(slug: slug, goals: asList(d['weekly_goals'])),
        if (empty)
          const EmptyView(icon: Icons.done_all, text: 'Nothing is assigned to you. Pick something from a project board, or enjoy the quiet.'),
        _Group(slug: slug, title: 'Overdue', items: overdue),
        _Group(slug: slug, title: 'Blocked', items: blocked),
        _Group(slug: slug, title: 'In progress', items: doing),
        _Group(slug: slug, title: 'Waiting on me to verify', items: waiting),
        _Group(slug: slug, title: 'Assigned to you', items: next),
        if (inbox > 0)
          Card(
            child: ListTile(
              leading: const Icon(Icons.inbox_outlined),
              title: Text('$inbox ${inbox == 1 ? 'suggestion is' : 'suggestions are'} waiting for triage'),
              subtitle: const Text('Open a project and choose Inbox.'),
            ),
          ),
      ]),
    );
  }
}

class _Tile extends StatelessWidget {
  const _Tile({required this.label, required this.value, required this.bg, required this.fg, this.solid = false, this.onTap});
  final String label;
  final int value;
  final Color bg; // soft tint, used in the light theme
  final Color fg; // matching text colour
  final bool solid; // true: filled with [fg] and white text (used for Urgent when it is not zero)
  final VoidCallback? onTap;
  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    final fill = dark ? null : (solid ? fg : bg);
    final text = dark ? null : (solid ? Colors.white : fg);
    return Material(
      color: fill ?? Theme.of(context).colorScheme.surfaceContainer,
      elevation: 1,
      shadowColor: const Color(0x1F2A2656),
      borderRadius: BorderRadius.circular(12),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
          child: Row(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.baseline, textBaseline: TextBaseline.alphabetic, children: [
            Text('$value', style: TextStyle(fontSize: 22, fontWeight: FontWeight.w800, color: text)),
            const SizedBox(width: 8),
            Text(label, style: Theme.of(context).textTheme.bodyMedium?.copyWith(color: text, fontWeight: FontWeight.w500)),
          ]),
        ),
      ),
    );
  }
}

class _Group extends StatelessWidget {
  const _Group({required this.slug, required this.title, required this.items});
  final String slug;
  final String title;
  final List<Item> items;
  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) return const SizedBox.shrink();
    final t = Theme.of(context);
    final dark = t.brightness == Brightness.dark;
    // Light theme: periwinkle rows with a violet-blue left edge.
    final stripe = dark ? t.colorScheme.primary : const Color(0xFF5F6FD6);
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(title, style: Theme.of(context).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
        const SizedBox(height: 6),
        Material(
          color: dark ? t.colorScheme.surfaceContainer : const Color(0xFFE6E9F8),
          elevation: 1,
          shadowColor: const Color(0x1A28327F),
          borderRadius: BorderRadius.circular(12),
          clipBehavior: Clip.antiAlias,
          child: Container(
            decoration: BoxDecoration(border: Border(left: BorderSide(color: stripe, width: 4))),
            child: Column(children: [
            for (var i = 0; i < items.length; i++) ...[
              if (i > 0) Divider(color: dark ? null : const Color(0x335F6FD6)),
              ListTile(
                dense: true,
                leading: KindChip(items[i].kind, compact: true),
                title: Text(items[i].title, maxLines: 1, overflow: TextOverflow.ellipsis),
                subtitle: Text('${items[i].key}${items[i].dueDate != null ? ' · due ${shortDate(items[i].dueDate)}' : ''}${items[i].blocked ? ' · blocked' : ''}'),
                trailing: Row(mainAxisSize: MainAxisSize.min, children: [PointsBadge(items[i].points), const SizedBox(width: 8), PriorityDot(items[i].priority)]),
                onTap: () => context.go('/w/$slug/i/${items[i].key}'),
              ),
            ],
          ]),
          ),
        ),
      ]),
    );
  }
}

/// Mountain header with a rotating mix of the user's own goals and agile quotes.
class _Hero extends StatelessWidget {
  const _Hero({required this.slug, required this.goals});
  final String slug;
  final List goals;

  String get _greeting {
    final h = DateTime.now().hour;
    return h < 12 ? 'Good morning' : h < 18 ? 'Good afternoon' : 'Good evening';
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context).textTheme;
    final name = context.read<AuthCubit>().state.name.split(' ').first;
    // Goals first so they get airtime, with a quote between each.
    final lines = <Inspiration>[];
    for (var i = 0; i < goals.length; i++) {
      final g = asJson(goals[i]);
      lines.add(Inspiration('${g['text']}', tag: '${g['project']}', by: g['kind'] == 'sprint' ? '${g['label']}' : 'Goal'));
      lines.add(quotes[i % quotes.length]);
    }
    if (lines.isEmpty) lines.addAll(quotes);
    return Padding(
      padding: EdgeInsets.zero,
      child: MountainBanner(
        height: 126,
        radius: 20,
        bottomInset: 12,
        child: LayoutBuilder(builder: (context, c) {
          // Quote sits 126 in from the left on wide screens; less on phones.
          final indent = c.maxWidth > 600 ? 126.0 : 6.0;
          const shadow = [Shadow(color: Color(0x8C14122B), blurRadius: 3, offset: Offset(0, 1))];
          return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(name.isEmpty ? _greeting : '$_greeting, $name', style: t.titleLarge?.copyWith(color: Colors.white, fontWeight: FontWeight.w700)),
            const SizedBox(height: 4),
            Expanded(
              child: Padding(
                padding: EdgeInsets.fromLTRB(indent + 14, 8, 24 + 14, 0),
                child: RotatingLine(
                  lines: lines,
                  maxLines: 2,
                  style: t.bodyLarge?.copyWith(color: Colors.white, fontStyle: FontStyle.italic, shadows: shadow),
                  small: t.bodyMedium?.copyWith(color: Colors.white.withValues(alpha: 0.85), shadows: shadow),
                ),
              ),
            ),
          ]);
        }),
      ),
    );
  }
}

/// "This week's goals": one line per project the user is working on.
class _WeekGoals extends StatelessWidget {
  const _WeekGoals({required this.slug, required this.goals});
  final String slug;
  final List<Json> goals;

  @override
  Widget build(BuildContext context) {
    if (goals.isEmpty) return const SizedBox.shrink();
    final t = Theme.of(context);
    final dark = t.brightness == Brightness.dark;
    final ink = dark ? null : const Color(0xFF4A2E12);
    final muted = TextStyle(color: dark ? t.colorScheme.onSurfaceVariant : const Color(0xFF8A5A33));
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Container(
        // Light theme: sunrise cream-to-peach with warm brown text.
        decoration: BoxDecoration(
          gradient: dark ? null : const LinearGradient(begin: Alignment.topLeft, end: Alignment.bottomRight, colors: [Color(0xFFFFF1D6), Color(0xFFFBD9C0)]),
          color: dark ? t.colorScheme.surfaceContainer : null,
          borderRadius: BorderRadius.circular(16),
          boxShadow: const [BoxShadow(color: Color(0x26784614), blurRadius: 6, offset: Offset(0, 2))],
        ),
        child: DefaultTextStyle.merge(
          style: TextStyle(color: ink),
          child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              Icon(Icons.flag_outlined, size: 18, color: dark ? t.colorScheme.primary : const Color(0xFFB4561B)),
              const SizedBox(width: 8),
              Text("This week's goals", style: t.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
            ]),
            const SizedBox(height: 6),
            for (final g in goals)
              InkWell(
                borderRadius: BorderRadius.circular(8),
                onTap: () => context.go('/w/$slug/p/${g['key']}/overview'),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: '${g['goal']}'.isEmpty
                      ? Text.rich(TextSpan(children: [
                          TextSpan(text: '${g['project']}: ', style: const TextStyle(fontWeight: FontWeight.w700)),
                          TextSpan(text: "No goal yet. Set this week's goal", style: muted.copyWith(fontStyle: FontStyle.italic)),
                        ]))
                      : Text.rich(TextSpan(children: [
                          TextSpan(text: '${g['project']}: ', style: const TextStyle(fontWeight: FontWeight.w700)),
                          TextSpan(text: '${g['goal']}'),
                          if (g['current'] != true) TextSpan(text: '  (from an earlier week)', style: muted.copyWith(fontSize: 12)),
                        ])),
                ),
              ),
          ]),
        ),
        ),
      ),
    );
  }
}

/// Urgent items assigned to me: a deep maroon panel with white text, hidden when empty.
class _Urgent extends StatelessWidget {
  const _Urgent({required this.slug, required this.items});
  final String slug;
  final List<Item> items;

  static const _bg = Color(0xFF7A1F2B);
  static const _soft = Color(0xFFF3C9D0);

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) return const SizedBox.shrink();
    final t = Theme.of(context).textTheme;
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Container(
        decoration: BoxDecoration(
          color: _bg,
          borderRadius: BorderRadius.circular(16),
          boxShadow: const [BoxShadow(color: Color(0x40470F18), blurRadius: 10, offset: Offset(0, 3))],
        ),
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            const Icon(Icons.priority_high, size: 20, color: Colors.white),
            const SizedBox(width: 6),
            Text('Urgent', style: t.titleMedium?.copyWith(color: Colors.white, fontWeight: FontWeight.w800)),
            const SizedBox(width: 8),
            Text('${items.length}', style: t.titleMedium?.copyWith(color: _soft, fontWeight: FontWeight.w700)),
          ]),
          const SizedBox(height: 4),
          for (final i in items)
            InkWell(
              borderRadius: BorderRadius.circular(8),
              onTap: () => context.go('/w/$slug/i/${i.key}'),
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 7),
                child: Row(children: [
                  Text(i.key, style: t.bodySmall?.copyWith(color: _soft)),
                  const SizedBox(width: 10),
                  Expanded(child: Text(i.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: t.bodyLarge?.copyWith(color: Colors.white, fontWeight: FontWeight.w600))),
                  if (i.dueDate != null) ...[
                    const SizedBox(width: 10),
                    Text(i.overdue ? 'Overdue ${shortDate(i.dueDate)}' : 'Due ${shortDate(i.dueDate)}', style: t.bodySmall?.copyWith(color: i.overdue ? Colors.white : _soft, fontWeight: i.overdue ? FontWeight.w800 : FontWeight.w400)),
                  ],
                ]),
              ),
            ),
        ]),
      ),
    );
  }
}
