import 'dart:math' as math;

import 'package:flutter/material.dart';

/// A calm mountain header drawn in code (no image files to ship). Put [child]
/// in the sky area at the top; the ridges sit along the bottom.
class MountainBanner extends StatelessWidget {
  const MountainBanner({super.key, required this.child, this.height = 200, this.radius = 0, this.bottomInset = 56});
  final Widget child;
  final double height;
  final double radius;
  final double bottomInset;

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    return ClipRRect(
      borderRadius: BorderRadius.circular(radius),
      child: SizedBox(
        height: height,
        width: double.infinity,
        child: Stack(children: [
          Positioned.fill(child: CustomPaint(painter: _MountainPainter(dark))),
          Positioned.fill(child: Padding(padding: EdgeInsets.fromLTRB(20, 16, 20, bottomInset), child: child)),
        ]),
      ),
    );
  }
}

// Smooth ridge from a few summed sines; deterministic so it never jumps.
Path _ridgePath(Size s, double base, double amp, double phase, double freq) {
  final p = Path()..moveTo(0, s.height);
  for (double x = 0; x <= s.width + 4; x += 4) {
    final t = x / s.width * math.pi * 2 * freq;
    final y = base - amp * (0.55 * math.sin(t + phase) + 0.3 * math.sin(2.3 * t + phase * 1.7).abs() + 0.15 * math.sin(5.1 * t + phase));
    p.lineTo(x, y);
  }
  return p..lineTo(s.width, s.height)..close();
}

/// Dark ridges along the bottom of the sidebar.
class RidgeFooter extends StatelessWidget {
  const RidgeFooter({super.key, this.height = 90});
  final double height;
  @override
  Widget build(BuildContext context) => IgnorePointer(child: SizedBox(height: height, width: double.infinity, child: CustomPaint(painter: _RidgePainter())));
}

class _RidgePainter extends CustomPainter {
  @override
  void paint(Canvas canvas, Size s) {
    const colors = [Color(0xFF3C3775), Color(0xFF332F66), Color(0xFF2B2758), Color(0xFF221F49)];
    const bases = [0.66, 0.74, 0.84, 0.94];
    const amps = [0.34, 0.3, 0.24, 0.16];
    for (var i = 0; i < colors.length; i++) {
      canvas.drawPath(_ridgePath(s, s.height * bases[i], s.height * amps[i], 1.1 + i * 1.9, 1.0 + i * 0.35), Paint()..color = colors[i]);
    }
  }

  @override
  bool shouldRepaint(_RidgePainter old) => false;
}

class _MountainPainter extends CustomPainter {
  _MountainPainter(this.dark);
  final bool dark;

  @override
  void paint(Canvas canvas, Size s) {
    final rect = Offset.zero & s;
    final sky = dark ? const [Color(0xFF141A33), Color(0xFF3A3466), Color(0xFFB36B6B)] : const [Color(0xFF2F3E7A), Color(0xFF7A74B8), Color(0xFFF2B48C)];
    canvas.drawRect(rect, Paint()..shader = LinearGradient(begin: Alignment.topCenter, end: Alignment.bottomCenter, colors: sky).createShader(rect));
    // Sun low on the right, softly glowing.
    final sun = Offset(s.width * 0.8, s.height * 0.62);
    canvas.drawCircle(sun, 46, Paint()..color = const Color(0xFFFFE2B8).withValues(alpha: dark ? 0.12 : 0.28)..maskFilter = const MaskFilter.blur(BlurStyle.normal, 24));
    canvas.drawCircle(sun, 17, Paint()..color = const Color(0xFFFFE9C7).withValues(alpha: dark ? 0.7 : 0.95));
    final layers = dark
        ? const [Color(0xFF4A4378), Color(0xFF332E5C), Color(0xFF211E43), Color(0xFF14122B)]
        : const [Color(0xFFA79FD0), Color(0xFF7C74B3), Color(0xFF574F92), Color(0xFF3A3470)];
    final bases = [0.66, 0.74, 0.84, 0.94];
    final amps = [0.34, 0.3, 0.24, 0.16];
    for (var i = 0; i < layers.length; i++) {
      canvas.drawPath(_ridgePath(s, s.height * bases[i], s.height * amps[i], 1.1 + i * 1.9, 1.0 + i * 0.35), Paint()..color = layers[i]);
    }
  }

  @override
  bool shouldRepaint(_MountainPainter old) => old.dark != dark;
}

/// The short mountain header with a white title and actions on the right.
class PageBanner extends StatelessWidget {
  const PageBanner({super.key, required this.title, this.leading, this.actions = const [], this.padding = const EdgeInsets.fromLTRB(16, 8, 16, 12)});
  final String title;
  final Widget? leading;
  final List<Widget> actions;
  final EdgeInsets padding;

  static const double height = 84;

  @override
  Widget build(BuildContext context) {
    const shadow = [Shadow(color: Color(0x8C14122B), blurRadius: 3, offset: Offset(0, 1))];
    final theme = Theme.of(context).copyWith(
      iconButtonTheme: IconButtonThemeData(style: IconButton.styleFrom(foregroundColor: Colors.white)),
      textButtonTheme: TextButtonThemeData(style: TextButton.styleFrom(foregroundColor: Colors.white)),
    );
    return Padding(
      padding: padding,
      child: MountainBanner(
        height: height,
        radius: 20,
        bottomInset: 16,
        child: Theme(
          data: theme,
          child: Row(children: [
            if (leading != null) leading!,
            Expanded(
              child: Text(
                title,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: Theme.of(context).textTheme.headlineSmall?.copyWith(color: Colors.white, fontWeight: FontWeight.w700, shadows: shadow),
              ),
            ),
            ...actions,
          ]),
        ),
      ),
    );
  }
}

/// Page header for the menu pages. Drop-in for AppBar(leading:, title:, actions:).
class SlateAppBar extends StatelessWidget implements PreferredSizeWidget {
  const SlateAppBar({super.key, required this.title, this.leading, this.actions = const []});
  final String title;
  final Widget? leading;
  final List<Widget> actions;

  @override
  Size get preferredSize => const Size.fromHeight(PageBanner.height + 20);

  @override
  Widget build(BuildContext context) => SafeArea(bottom: false, child: PageBanner(title: title, leading: leading, actions: actions));
}
