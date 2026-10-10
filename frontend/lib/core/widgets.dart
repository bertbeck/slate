import 'package:flutter/material.dart';

import 'models.dart';

/// A page-width constraint that centres content on wide screens.
class Constrained extends StatelessWidget {
  const Constrained({super.key, required this.child, this.maxWidth = 1100, this.padding = const EdgeInsets.all(16)});
  final Widget child;
  final double maxWidth;
  final EdgeInsets padding;

  @override
  Widget build(BuildContext context) => Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: BoxConstraints(maxWidth: maxWidth),
          child: Padding(padding: padding, child: child),
        ),
      );
}

class LoadingView extends StatelessWidget {
  const LoadingView({super.key});
  @override
  Widget build(BuildContext context) => const Center(child: CircularProgressIndicator());
}

class ErrorView extends StatelessWidget {
  const ErrorView({super.key, required this.message, this.onRetry});
  final String message;
  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) => Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Text(message, textAlign: TextAlign.center),
            if (onRetry != null) ...[
              const SizedBox(height: 12),
              OutlinedButton(onPressed: onRetry, child: const Text('Try again')),
            ],
          ]),
        ),
      );
}

/// Empty state with at most one action.
class EmptyView extends StatelessWidget {
  const EmptyView({super.key, required this.icon, required this.text, this.action, this.onAction});
  final IconData icon;
  final String text;
  final String? action;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) => Center(
        child: Padding(
          padding: const EdgeInsets.all(32),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            Icon(icon, size: 40, color: Theme.of(context).colorScheme.outline),
            const SizedBox(height: 12),
            Text(text, textAlign: TextAlign.center, style: Theme.of(context).textTheme.bodyLarge),
            if (action != null) ...[
              const SizedBox(height: 16),
              FilledButton(onPressed: onAction, child: Text(action!)),
            ],
          ]),
        ),
      );
}

class Avatar extends StatelessWidget {
  const Avatar(this.person, {super.key, this.size = 24});
  final Person? person;
  final double size;

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    if (person == null) {
      return Icon(Icons.account_circle_outlined, size: size, color: cs.outline);
    }
    return Tooltip(
      message: person!.name,
      child: CircleAvatar(
        radius: size / 2,
        backgroundColor: cs.primaryContainer,
        child: Text(person!.initials, style: TextStyle(fontSize: size * 0.4, color: cs.onPrimaryContainer)),
      ),
    );
  }
}

class KindChip extends StatelessWidget {
  const KindChip(this.kind, {super.key, this.compact = false});
  final String kind;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final c = kindColor(kind);
    return Row(mainAxisSize: MainAxisSize.min, children: [
      Icon(kindIcon(kind), size: 16, color: c),
      if (!compact) ...[
        const SizedBox(width: 4),
        Text(kindLabel(kind), style: TextStyle(color: c, fontSize: 12, fontWeight: FontWeight.w600)),
      ],
    ]);
  }
}

class PriorityDot extends StatelessWidget {
  const PriorityDot(this.priority, {super.key});
  final String priority;
  @override
  Widget build(BuildContext context) => Tooltip(
        message: priority,
        child: Container(
          width: 9,
          height: 9,
          decoration: BoxDecoration(color: priorityColor(priority), shape: BoxShape.circle),
        ),
      );
}

class PointsBadge extends StatelessWidget {
  const PointsBadge(this.points, {super.key});
  final int? points;
  @override
  Widget build(BuildContext context) {
    if (points == null) return const SizedBox.shrink();
    final cs = Theme.of(context).colorScheme;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 1),
      decoration: BoxDecoration(color: cs.surfaceContainerHighest, borderRadius: BorderRadius.circular(10)),
      child: Text('$points', style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600)),
    );
  }
}

class SmallChip extends StatelessWidget {
  const SmallChip(this.text, {super.key, this.color, this.icon});
  final String text;
  final Color? color;
  final IconData? icon;
  @override
  Widget build(BuildContext context) {
    final c = color ?? Theme.of(context).colorScheme.outline;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: c.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Row(mainAxisSize: MainAxisSize.min, children: [
        if (icon != null) ...[Icon(icon, size: 12, color: c), const SizedBox(width: 3)],
        Text(text, style: TextStyle(fontSize: 11, color: c, fontWeight: FontWeight.w600)),
      ]),
    );
  }
}

/// Honest progress: says what it counts.
class ProgressLine extends StatelessWidget {
  const ProgressLine(this.progress, {super.key});
  final Json? progress;

  @override
  Widget build(BuildContext context) {
    final p = progress;
    if (p == null) return const SizedBox.shrink();
    final pct = ((p['percent'] as num?) ?? 0).toDouble();
    final unit = p['basis'] == 'points' ? 'points' : 'items';
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      ClipRRect(
        borderRadius: BorderRadius.circular(4),
        child: LinearProgressIndicator(value: (pct / 100).clamp(0.0, 1.0).toDouble(), minHeight: 6),
      ),
      const SizedBox(height: 4),
      Text('${p['done']} of ${p['total']} $unit done · ${pct.round()}%',
          style: Theme.of(context).textTheme.bodySmall),
    ]);
  }
}

String shortDate(String? iso) {
  if (iso == null || iso.isEmpty) return '';
  final d = DateTime.tryParse(iso);
  if (d == null) return iso;
  const m = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  return '${m[d.month - 1]} ${d.day}';
}

String isoDate(DateTime d) =>
    '${d.year.toString().padLeft(4, '0')}-${d.month.toString().padLeft(2, '0')}-${d.day.toString().padLeft(2, '0')}';

String ago(String? iso) {
  final d = DateTime.tryParse(iso ?? '');
  if (d == null) return '';
  final diff = DateTime.now().difference(d.toLocal());
  if (diff.inMinutes < 1) return 'just now';
  if (diff.inHours < 1) return '${diff.inMinutes}m ago';
  if (diff.inDays < 1) return '${diff.inHours}h ago';
  if (diff.inDays < 30) return '${diff.inDays}d ago';
  return shortDate(iso);
}

void toast(BuildContext context, String message) {
  ScaffoldMessenger.of(context)
    ..hideCurrentSnackBar()
    ..showSnackBar(SnackBar(content: Text(message), behavior: SnackBarBehavior.floating));
}

/// Runs [fn], showing the API error as a toast. Returns true on success.
Future<bool> guard(BuildContext context, Future<void> Function() fn) async {
  try {
    await fn();
    return true;
  } catch (e) {
    if (context.mounted) toast(context, e.toString());
    return false;
  }
}
