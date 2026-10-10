import 'package:flutter/material.dart';

import 'app/app.dart';
import 'core/api_client.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final api = await ApiClient.create();
  runApp(SlateApp(api: api));
}
