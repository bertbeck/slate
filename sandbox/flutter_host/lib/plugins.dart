import 'package:slate_sdk/slate_sdk.dart';
import 'package:slate_time_tracker/slate_time_tracker.dart';

/// Plugins this sandbox app can show. Add your own plugin here (and to
/// pubspec.yaml). A plugin's slots appear only when the staging server has it
/// loaded, exactly like in Slate.
final SlatePluginRegistry registry = SlatePluginRegistry()..register(slatePlugin());
