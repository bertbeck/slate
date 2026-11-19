import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// The chosen theme: follows the device until the person toggles it.
final ValueNotifier<ThemeMode> themeMode = ValueNotifier(ThemeMode.system);

const _key = 'slate.theme';

Future<void> loadThemeMode() async {
  try {
    final p = await SharedPreferences.getInstance();
    themeMode.value = switch (p.getString(_key)) {
      'light' => ThemeMode.light,
      'dark' => ThemeMode.dark,
      _ => ThemeMode.system,
    };
  } catch (_) {}
}

/// Switch between light and dark, based on what is showing now.
Future<void> toggleTheme(BuildContext context) async {
  final dark = Theme.of(context).brightness == Brightness.dark;
  themeMode.value = dark ? ThemeMode.light : ThemeMode.dark;
  try {
    final p = await SharedPreferences.getInstance();
    await p.setString(_key, dark ? 'light' : 'dark');
  } catch (_) {}
}
