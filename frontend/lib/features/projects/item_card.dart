import 'package:flutter/material.dart';

import '../../core/models.dart';
import '../../core/widgets.dart';

/// Compact card used on the board and in lists on small screens.
class ItemCard extends StatelessWidget {
  const ItemCard({super.key, required this.item, required this.onTap, this.showStatus = false});
  final Item item;
  final VoidCallback onTap;
  final bool showStatus;

  @override
  Widget build(BuildContext context) {
    final cs = Theme.of(context).colorScheme;
    return Card(
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Container(
          decoration: BoxDecoration(
            border: Border(left: BorderSide(color: item.blocked ? Colors.red : kindColor(item.kind), width: 4)),
          ),
          padding: const EdgeInsets.fromLTRB(10, 8, 10, 8),
          child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Row(children: [
              KindChip(item.kind, compact: true),
              const SizedBox(width: 6),
              Text(item.key, style: TextStyle(fontSize: 11, color: cs.outline)),
              const Spacer(),
              if (item.needsVerification)
                Tooltip(
                  message: item.verified ? 'Verified' : 'Needs verification',
                  child: Icon(item.verified ? Icons.verified : Icons.shield_outlined, size: 16, color: item.verified ? Colors.green : cs.outline),
                ),
              PriorityDot(item.priority),
            ]),
            const SizedBox(height: 6),
            Text(item.title, maxLines: 3, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w500)),
            if (item.blocked && item.blockedReason.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 4),
                child: Text('Blocked: ${item.blockedReason}', style: const TextStyle(fontSize: 11, color: Colors.red), maxLines: 2),
              ),
            const SizedBox(height: 8),
            Row(children: [
              PointsBadge(item.points),
              if (item.dueDate != null) ...[
                const SizedBox(width: 6),
                SmallChip(shortDate(item.dueDate), color: item.overdue ? Colors.red : null, icon: Icons.event_outlined),
              ],
              if (item.childCount > 0) ...[
                const SizedBox(width: 6),
                SmallChip('${item.childDone}/${item.childCount}', icon: Icons.subdirectory_arrow_right),
              ],
              if (showStatus) ...[const SizedBox(width: 6), SmallChip(statusLabel(item.status))],
              const Spacer(),
              Avatar(item.assignee, size: 22),
            ]),
          ]),
        ),
      ),
    );
  }
}
