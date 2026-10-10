import 'package:flutter/material.dart';
import 'package:google_fonts/google_fonts.dart';

const kBrand = Color(0xFF4F46E5);

ThemeData buildTheme(Brightness b) {
  final scheme = ColorScheme.fromSeed(seedColor: kBrand, brightness: b);
  final dark = b == Brightness.dark;
  final base = ThemeData(colorScheme: scheme, useMaterial3: true, brightness: b);
  // Light: lavender-grey page, white cards lifted by a faint shadow.
  const page = Color(0xFFF3F2FA);
  const line = Color(0xFFE1DFF0);
  return base.copyWith(
    textTheme: GoogleFonts.interTextTheme(base.textTheme),
    scaffoldBackgroundColor: dark ? const Color(0xFF0F1115) : page,
    cardTheme: CardThemeData(
      elevation: dark ? 0 : 1,
      color: dark ? null : Colors.white,
      shadowColor: const Color(0x332A2656),
      surfaceTintColor: Colors.transparent,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: dark ? BorderSide(color: scheme.outlineVariant) : BorderSide.none,
      ),
    ),
    chipTheme: ChipThemeData(
      backgroundColor: dark ? null : Colors.white,
      side: dark ? null : BorderSide.none,
      elevation: dark ? 0 : 1,
      shadowColor: const Color(0x332A2656),
      surfaceTintColor: Colors.transparent,
    ),
    appBarTheme: const AppBarTheme(centerTitle: false, elevation: 0, scrolledUnderElevation: 0),
    inputDecorationTheme: InputDecorationTheme(
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(10), borderSide: dark ? const BorderSide() : const BorderSide(color: line)),
      enabledBorder: dark ? null : OutlineInputBorder(borderRadius: BorderRadius.circular(10), borderSide: const BorderSide(color: line)),
      fillColor: dark ? null : Colors.white,
      isDense: true,
    ),
    dividerTheme: DividerThemeData(color: dark ? scheme.outlineVariant : line, space: 1),
  );
}
