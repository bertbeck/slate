import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

/// A line shown in a [RotatingLine]: a quote or one of the user's own goals.
class Inspiration {
  const Inspiration(this.text, {this.by = '', this.tag = ''});
  final String text;
  final String by;
  final String tag;
}

/// Short, agile-flavoured lines. The first group is from the Agile Manifesto
/// and its principles; the rest are old wisdom that fits.
const quotes = <Inspiration>[
  Inspiration('Simplicity, the art of maximizing the amount of work not done, is essential.', by: 'Agile Manifesto'),
  Inspiration('Working software is the primary measure of progress.', by: 'Agile Manifesto'),
  Inspiration('Responding to change over following a plan.', by: 'Agile Manifesto'),
  Inspiration('Individuals and interactions over processes and tools.', by: 'Agile Manifesto'),
  Inspiration('Deliver value early and continuously.', by: 'Agile Manifesto'),
  Inspiration('Build projects around motivated individuals. Give them the support they need, and trust them to get the job done.', by: 'Agile Manifesto'),
  Inspiration('At regular intervals, the team reflects on how to become more effective, then tunes and adjusts.', by: 'Agile Manifesto'),
  Inspiration('Plans are worthless, but planning is everything.', by: 'Dwight D. Eisenhower'),
  Inspiration('Make it work, make it right, make it fast.', by: 'Kent Beck'),
  Inspiration('Perfection is achieved, not when there is nothing more to add, but when there is nothing left to take away.', by: 'Antoine de Saint-Exupéry'),
  Inspiration('A journey of a thousand miles begins with a single step.', by: 'Lao Tzu'),
  Inspiration('Small steps, taken every day, climb the mountain.', by: 'Slate'),
  Inspiration('Ship small. Learn fast. Go again.', by: 'Slate'),
  Inspiration('Finish one thing today that you can point to.', by: 'Slate'),
  Inspiration('The summit is just a long list of small, finished things.', by: 'Slate'),
];

/// Cross-fades through [lines], one every [every]. Tap to skip ahead.
class RotatingLine extends StatefulWidget {
  const RotatingLine({super.key, required this.lines, this.every = const Duration(seconds: 16), this.style, this.small, this.maxLines = 4});
  final List<Inspiration> lines;
  final Duration every;
  final TextStyle? style;
  final TextStyle? small;
  final int maxLines;

  @override
  State<RotatingLine> createState() => _RotatingLineState();
}

class _RotatingLineState extends State<RotatingLine> {
  late int _i = DateTime.now().millisecondsSinceEpoch ~/ 1000 % math.max(1, widget.lines.length);
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(widget.every, (_) => _next());
  }

  void _next() {
    if (!mounted || widget.lines.isEmpty) return;
    setState(() => _i = (_i + 1) % widget.lines.length);
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (widget.lines.isEmpty) return const SizedBox.shrink();
    final l = widget.lines[_i % widget.lines.length];
    final attribution = [if (l.tag.isNotEmpty) l.tag, if (l.by.isNotEmpty) l.by].join(' · ');
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: _next,
      child: AnimatedSwitcher(
        // Old quote fades out over 3s, then the new one fades in over 3s.
        duration: const Duration(seconds: 6),
        switchInCurve: const Interval(0.5, 1.0),
        switchOutCurve: const Interval(0.5, 1.0),
        layoutBuilder: (current, previous) => Stack(alignment: Alignment.topLeft, children: [...previous, if (current != null) current]),
        child: SizedBox(
          key: ValueKey('$_i-${l.text}'),
          width: double.infinity,
          // The author follows the quote on its last line: "quote - Author".
          child: Text.rich(
            TextSpan(text: l.text, children: [
              if (attribution.isNotEmpty) TextSpan(text: ' - $attribution', style: widget.small?.copyWith(fontStyle: FontStyle.normal)),
            ]),
            style: widget.style,
            maxLines: widget.maxLines,
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ),
    );
  }
}
