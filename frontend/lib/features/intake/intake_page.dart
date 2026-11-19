import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';
import '../../core/widgets.dart';

/// Public page, no sign-in: anyone with the link can send a suggestion or issue.
class IntakePage extends StatefulWidget {
  const IntakePage({super.key, required this.token});
  final String token;
  @override
  State<IntakePage> createState() => _IntakePageState();
}

class _IntakePageState extends State<IntakePage> {
  Json? _info;
  String? _error;
  final _title = TextEditingController();
  final _desc = TextEditingController();
  final _name = TextEditingController();
  final _email = TextEditingController();
  String _kind = 'suggestion';
  PlatformFile? _file;
  bool _busy = false;
  bool _sent = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final r = await context.read<ApiClient>().get('/intake/${widget.token}');
      setState(() => _info = asJson(r));
    } catch (e) {
      setState(() => _error = e.toString());
    }
  }

  Future<void> _pickFile() async {
    final res = await FilePicker.platform.pickFiles(withData: true);
    if (res == null || res.files.isEmpty) return;
    final f = res.files.first;
    if (f.size > 10 * 1024 * 1024) {
      if (mounted) toast(context, 'Files can be up to 10 MB.');
      return;
    }
    setState(() => _file = f);
  }

  Future<void> _send() async {
    if (_title.text.trim().isEmpty) {
      toast(context, 'Please add a short title.');
      return;
    }
    setState(() => _busy = true);
    final ok = await guard(context, () async {
      final api = context.read<ApiClient>();
      final fields = {
        'title': _title.text.trim(),
        'description': _desc.text.trim(),
        'kind': _kind,
        'name': _name.text.trim(),
        'email': _email.text.trim(),
      };
      final f = _file;
      if (f != null && f.bytes != null) {
        await api.postForm('/intake/${widget.token}', fields, f.name, f.bytes!);
      } else {
        await api.post('/intake/${widget.token}', fields);
      }
    });
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (ok) _sent = true;
    });
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context);
    return Scaffold(
      body: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 480),
            child: _error != null
                ? ErrorView(message: _error!)
                : _info == null
                    ? const LoadingView()
                    : _sent
                        ? Column(mainAxisSize: MainAxisSize.min, children: [
                            const Icon(Icons.check_circle_outline, size: 48, color: Colors.green),
                            const SizedBox(height: 12),
                            Text('Thank you', style: t.textTheme.headlineSmall),
                            const SizedBox(height: 8),
                            Text('Your note went to the ${_info!['project_name']} team.', textAlign: TextAlign.center),
                            TextButton(
                              onPressed: () => setState(() {
                                _sent = false;
                                _title.clear();
                                _desc.clear();
                                _file = null;
                              }),
                              child: const Text('Send another'),
                            ),
                          ])
                        : Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
                            Text('${_info!['project_name']}', style: t.textTheme.headlineSmall),
                            const SizedBox(height: 4),
                            const Text('Tell the team what you would like or what is wrong. No account needed.'),
                            const SizedBox(height: 20),
                            SegmentedButton<String>(
                              showSelectedIcon: false,
                              segments: const [
                                ButtonSegment(value: 'suggestion', label: Text('Suggestion'), icon: Icon(Icons.lightbulb_outline)),
                                ButtonSegment(value: 'issue', label: Text('Problem'), icon: Icon(Icons.error_outline)),
                              ],
                              selected: {_kind},
                              onSelectionChanged: (s) => setState(() => _kind = s.first),
                            ),
                            const SizedBox(height: 16),
                            TextField(controller: _title, decoration: const InputDecoration(labelText: 'Short title')),
                            const SizedBox(height: 12),
                            TextField(controller: _desc, minLines: 4, maxLines: 8, decoration: const InputDecoration(labelText: 'Details (optional)')),
                            const SizedBox(height: 12),
                            TextField(controller: _name, decoration: const InputDecoration(labelText: 'Your name (optional)')),
                            const SizedBox(height: 12),
                            TextField(controller: _email, keyboardType: TextInputType.emailAddress, decoration: const InputDecoration(labelText: 'Your email (optional)')),
                            const SizedBox(height: 12),
                            Row(children: [
                              OutlinedButton.icon(
                                onPressed: _busy ? null : _pickFile,
                                icon: const Icon(Icons.attach_file, size: 18),
                                label: Text(_file == null ? 'Attach a screenshot or file (optional)' : _file!.name),
                              ),
                              if (_file != null) IconButton(onPressed: () => setState(() => _file = null), icon: const Icon(Icons.close, size: 18), tooltip: 'Remove'),
                            ]),
                            const SizedBox(height: 16),
                            FilledButton(onPressed: _busy ? null : _send, child: Text(_busy ? 'Sending…' : 'Send')),
                          ]),
          ),
        ),
      ),
    );
  }
}
