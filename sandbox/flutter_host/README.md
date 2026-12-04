# Slate plugin sandbox app

A minimal Slate shell that renders plugin UI slots (item side panel, project tabs, workspace settings, sidebar entries) against the sandbox staging API. You can see your plugin's UI without Slate's real app.

```bash
make sandbox-up                    # staging API on http://localhost:8040
cd sandbox/flutter_host
flutter pub get
flutter run -d chrome              # or: --dart-define=SANDBOX_URL=http://host:8040
```

Sign in as any demo user. Changing an item's status, or adding a comment, fires the same events Slate does.

To show your own plugin, add it to `pubspec.yaml` and register it in `lib/plugins.dart`.
