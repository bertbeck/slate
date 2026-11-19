import 'package:flutter/material.dart';
import 'package:flutter_web_plugins/url_strategy.dart';

import 'app/app.dart';
import 'core/api_client.dart';
import 'core/theme_mode.dart';

Future<void> main() async {
  usePathUrlStrategy(); // clean web URLs (/w/acme/i/BAG-1, /intake/<token>) instead of /#/...
  WidgetsFlutterBinding.ensureInitialized();
  await loadThemeMode();
  final api = await ApiClient.create();
  runApp(SlateApp(api: api));
}
