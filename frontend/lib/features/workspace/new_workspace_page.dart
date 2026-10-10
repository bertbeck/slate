import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import '../auth/auth_cubit.dart';

class NewWorkspacePage extends StatefulWidget {
  const NewWorkspacePage({super.key});
  @override
  State<NewWorkspacePage> createState() => _NewWorkspacePageState();
}

class _NewWorkspacePageState extends State<NewWorkspacePage> {
  final _name = TextEditingController();
  bool _busy = false;

  Future<void> _create() async {
    if (_name.text.trim().isEmpty) return;
    setState(() => _busy = true);
    final api = context.read<ApiClient>();
    final auth = context.read<AuthCubit>();
    String? slug;
    final ok = await guard(context, () async {
      final r = asJson(await api.post('/workspaces', {'name': _name.text.trim()}));
      slug = '${r['slug']}';
      await auth.refresh();
    });
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok && slug != null) context.go('/w/$slug/projects');
  }

  @override
  Widget build(BuildContext context) {
    final hasWs = context.read<AuthCubit>().state.workspaces.isNotEmpty;
    return Scaffold(
      appBar: hasWs ? AppBar(leading: BackButton(onPressed: () => context.go('/'))) : null,
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              Text(hasWs ? 'New workspace' : 'Welcome to Slate', style: Theme.of(context).textTheme.headlineSmall),
              const SizedBox(height: 8),
              const Text('A workspace is your team: its people, projects and sprints. You can invite people next.'),
              const SizedBox(height: 24),
              TextField(
                controller: _name,
                autofocus: true,
                decoration: const InputDecoration(labelText: 'Workspace name'),
                onSubmitted: (_) => _create(),
              ),
              const SizedBox(height: 16),
              FilledButton(onPressed: _busy ? null : _create, child: Text(_busy ? 'Creating…' : 'Create workspace')),
            ]),
          ),
        ),
      ),
    );
  }
}
