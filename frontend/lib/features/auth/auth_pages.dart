import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../../core/api_client.dart';
import '../../core/inspiration.dart';
import '../../core/mountains.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';
import 'auth_cubit.dart';

class SplashPage extends StatelessWidget {
  const SplashPage({super.key});
  @override
  Widget build(BuildContext context) => const Scaffold(body: LoadingView());
}

class SignInPage extends StatefulWidget {
  const SignInPage({super.key, this.from});
  final String? from;
  @override
  State<SignInPage> createState() => _SignInPageState();
}

class _SignInPageState extends State<SignInPage> {
  final _email = TextEditingController();
  bool _busy = false;
  bool _sent = false;
  String? _devLink;
  String? _error;

  Future<void> _send() async {
    final email = _email.text.trim();
    if (!email.contains('@')) {
      setState(() => _error = 'Enter your email address.');
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final api = context.read<ApiClient>();
      if (widget.from != null) await api.setPendingRoute(widget.from);
      final link = await context.read<AuthCubit>().requestLink(email, next: widget.from);
      setState(() {
        _sent = true;
        _devLink = link;
      });
    } catch (e) {
      setState(() => _error = e.toString());
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openDevLink() async {
    final link = _devLink ?? '';
    final q = link.indexOf('?');
    final token = q < 0 ? null : Uri.splitQueryString(link.substring(q + 1))['token'];
    if (token != null) context.go('/auth/verify?token=${Uri.encodeQueryComponent(token)}');
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context);
    return Scaffold(
      body: Column(children: [
        MountainBanner(
          height: 240,
          child: Column(mainAxisAlignment: MainAxisAlignment.center, crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text('Slate', style: t.textTheme.displayMedium?.copyWith(fontWeight: FontWeight.w800, color: Colors.white)),
            const SizedBox(height: 4),
            Text('Projects, without the project.', style: t.textTheme.titleMedium?.copyWith(color: Colors.white.withValues(alpha: 0.9))),
          ]),
        ),
        Expanded(
          child: SingleChildScrollView(
            child: Center(
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 400),
                child: Padding(
                  padding: const EdgeInsets.all(24),
                  child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              if (!_sent) ...[
                TextField(
                  controller: _email,
                  autofocus: true,
                  keyboardType: TextInputType.emailAddress,
                  autofillHints: const [AutofillHints.email],
                  decoration: InputDecoration(labelText: 'Email', errorText: _error),
                  onSubmitted: (_) => _send(),
                ),
                const SizedBox(height: 16),
                FilledButton(
                  onPressed: _busy ? null : _send,
                  child: Text(_busy ? 'Sending…' : 'Email me a sign-in link'),
                ),
                const SizedBox(height: 12),
                Text('No passwords. We email you a link that signs you in.', style: t.textTheme.bodySmall),
              ] else ...[
                const Icon(Icons.mark_email_read_outlined, size: 40),
                const SizedBox(height: 12),
                Text('Check your email', style: t.textTheme.titleLarge, textAlign: TextAlign.center),
                const SizedBox(height: 8),
                Text('We sent a sign-in link to ${_email.text.trim()}.', textAlign: TextAlign.center),
                if (_devLink != null) ...[
                  const SizedBox(height: 20),
                  OutlinedButton(onPressed: _openDevLink, child: const Text('Open the sign-in link (dev)')),
                ],
                TextButton(onPressed: () => setState(() => _sent = false), child: const Text('Use a different email')),
              ],
                    const SizedBox(height: 32),
                    RotatingLine(
                      lines: quotes,
                      style: t.textTheme.bodyLarge?.copyWith(fontStyle: FontStyle.italic),
                      small: t.textTheme.bodySmall,
                    ),
                  ]),
                ),
              ),
            ),
          ),
        ),
      ]),
    );
  }
}

class VerifyPage extends StatefulWidget {
  const VerifyPage({super.key, required this.token});
  final String token;
  @override
  State<VerifyPage> createState() => _VerifyPageState();
}

class _VerifyPageState extends State<VerifyPage> {
  String? _error;

  @override
  void initState() {
    super.initState();
    _run();
  }

  Future<void> _run() async {
    try {
      final api = context.read<ApiClient>();
      await context.read<AuthCubit>().verify(widget.token);
      final next = api.pendingRoute;
      await api.setPendingRoute(null);
      if (mounted) context.go(next ?? '/');
    } catch (e) {
      if (mounted) setState(() => _error = e.toString());
    }
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        body: _error != null
            ? ErrorView(message: 'That link did not work: $_error', onRetry: () => context.go('/signin'))
            : const LoadingView(),
      );
}

/// Preview and accept an invitation.
class InvitePage extends StatefulWidget {
  const InvitePage({super.key, required this.token});
  final String token;
  @override
  State<InvitePage> createState() => _InvitePageState();
}

class _InvitePageState extends State<InvitePage> {
  Json? _preview;
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await context.read<ApiClient>().get('/invitations/preview', query: {'token': widget.token});
      setState(() => _preview = asJson(r));
    } catch (e) {
      setState(() => _error = e.toString());
    }
  }

  Future<void> _accept() async {
    final auth = context.read<AuthCubit>();
    if (auth.state.status != AuthStatus.signedIn) {
      context.go('/signin?from=${Uri.encodeQueryComponent('/invite?token=${widget.token}')}');
      return;
    }
    setState(() => _busy = true);
    try {
      final r = asJson(await context.read<ApiClient>().post('/invitations/accept', {'token': widget.token}));
      await auth.refresh();
      final slug = '${r['slug'] ?? ''}';
      if (mounted) context.go(slug.isEmpty ? '/' : '/w/$slug');
    } catch (e) {
      if (mounted) {
        setState(() => _busy = false);
        toast(context, e.toString());
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final p = _preview;
    return Scaffold(
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: _error != null
                ? ErrorView(message: _error!)
                : p == null
                    ? const LoadingView()
                    : Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                        Text('You are invited', style: Theme.of(context).textTheme.headlineSmall),
                        const SizedBox(height: 12),
                        Text('${p['invited_by'] ?? 'Someone'} invited you to ${p['workspace_name']} as ${p['role']}.'),
                        const SizedBox(height: 24),
                        if (p['status'] == 'pending')
                          FilledButton(onPressed: _busy ? null : _accept, child: const Text('Accept invitation'))
                        else
                          Text('This invitation is ${p['status']}.'),
                      ]),
          ),
        ),
      ),
    );
  }
}
