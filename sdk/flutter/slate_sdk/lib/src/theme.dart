import 'dart:ui' show FontFeature;

import 'package:flutter/material.dart';

/// Slate's design tokens, so plugins match the app without importing it.
/// Colours that depend on light or dark mode come from the [ColorScheme].
class SlateTokens {
  SlateTokens._();

  /// Slate's brand colour (indigo).
  static const Color brand = Color(0xFF4F46E5);

  /// Card and dialog corner radius.
  static const double radius = 12;

  /// Text field and small control radius.
  static const double fieldRadius = 10;

  /// Spacing scale: 4, 8, 12, 16, 24.
  static const double xs = 4, sm = 8, md = 12, lg = 16, xl = 24;

  /// Muted text (labels, captions) for the current theme.
  static Color muted(BuildContext context) => Theme.of(context).colorScheme.outline;

  /// Section title style used in side panels and settings cards.
  static TextStyle? sectionTitle(BuildContext context) => Theme.of(context).textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w600);

  /// Large numeric style for totals and timers.
  static TextStyle? figure(BuildContext context) =>
      Theme.of(context).textTheme.headlineSmall?.copyWith(fontFeatures: const [FontFeature.tabularFigures()]);

  /// The standard rounded border for a plugin card.
  static ShapeBorder cardShape(BuildContext context) => RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(radius),
        side: BorderSide(color: Theme.of(context).colorScheme.outlineVariant),
      );
}
