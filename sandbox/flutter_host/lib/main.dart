import 'package:flutter/material.dart';
import 'package:slate_sdk/slate_sdk.dart';

import 'api.dart';
import 'screens.dart';

void main() => runApp(const SandboxApp());

/// The sandbox shell: pick a demo user and workspace, then browse projects and
/// items with every enabled plugin slot rendered.
class SandboxApp extends StatelessWidget {
  const SandboxApp({super.key});

  @override
  Widget build(BuildContext context) => MaterialApp(
        title: 'Slate plugin sandbox',
        debugShowCheckedModeBanner: false,
        theme: ThemeData(colorScheme: ColorScheme.fromSeed(seedColor: SlateTokens.brand), useMaterial3: true),
        darkTheme: ThemeData(
            colorScheme: ColorScheme.fromSeed(seedColor: SlateTokens.brand, brightness: Brightness.dark), useMaterial3: true),
        home: const SignInScreen(),
      );
}

/// Lists the demo users and their workspaces.
class SignInScreen extends StatefulWidget {
  const SignInScreen({super.key});
  @override
  State<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends State<SignInScreen> {
  late Future<List<Map<String, dynamic>>> _users = fetchSandboxUsers();

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Slate plugin sandbox'), actions: [
          IconButton(
            tooltip: 'Reset to seed data',
            icon: const Icon(Icons.restart_alt),
            onPressed: () async {
              await resetSandbox();
              setState(() => _users = fetchSandboxUsers());
            },
          ),
        ]),
        body: FutureBuilder<List<Map<String, dynamic>>>(
          future: _users,
          builder: (context, snap) {
            if (snap.hasError) {
              return Center(child: Padding(padding: const EdgeInsets.all(24), child: Text('${snap.error}')));
            }
            if (!snap.hasData) return const Center(child: CircularProgressIndicator());
            return ListView(padding: const EdgeInsets.all(16), children: [
              const Text('Sign in as a demo user, then pick a workspace. All data is fake.'),
              const SizedBox(height: 12),
              for (final u in snap.data!)
                Card(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    ListTile(title: Text('${u['name']}'), subtitle: Text('${u['email']}')),
                    for (final m in asList(u['workspaces']))
                      ListTile(
                        dense: true,
                        leading: const Icon(Icons.workspaces_outline),
                        title: Text('${m['workspace']}'),
                        subtitle: Text('${m['role']}'),
                        trailing: const Icon(Icons.chevron_right),
                        onTap: () => Navigator.of(context).push(MaterialPageRoute(
                          builder: (_) => WorkspaceScreen(api: SandboxApi('${u['token']}'), userId: '${u['id']}', slug: '${m['workspace']}'),
                        )),
                      ),
                  ]),
                ),
            ]);
          },
        ),
      );
}
