import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'models.dart';

/// A text field that suggests workspace members when the user types `@`.
///
/// The server resolves the final text (SPEC §3.8); this only helps people type
/// a name that will match. Guests are left out because they cannot be mentioned.
class MentionField extends StatefulWidget {
  const MentionField({
    super.key,
    required this.controller,
    required this.members,
    this.decoration,
    this.minLines = 1,
    this.maxLines = 6,
  });

  final TextEditingController controller;
  final List<Json> members;
  final InputDecoration? decoration;
  final int minLines;
  final int maxLines;

  @override
  State<MentionField> createState() => _MentionFieldState();
}

class _MentionFieldState extends State<MentionField> {
  static final _active = RegExp(r'(?:^|[\s(])@([A-Za-z0-9._\-]*)$');

  List<Json> _matches = const [];
  int _selected = 0;
  int _atStart = -1;

  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_update);
  }

  @override
  void didUpdateWidget(MentionField old) {
    super.didUpdateWidget(old);
    if (old.controller != widget.controller) {
      old.controller.removeListener(_update);
      widget.controller.addListener(_update);
    }
  }

  @override
  void dispose() {
    widget.controller.removeListener(_update);
    super.dispose();
  }

  String _first(Json m) => '${m['name'] ?? ''}'.trim().split(RegExp(r'\s+')).first;
  String _local(Json m) => '${m['email'] ?? ''}'.split('@').first;

  /// What gets inserted: the first name, or the email name when first names clash.
  String _handle(Json m) {
    final first = _first(m);
    final clash = widget.members.where((o) => o['role'] != 'guest' && _first(o).toLowerCase() == first.toLowerCase()).length > 1;
    return (first.isEmpty || clash) ? _local(m) : first;
  }

  void _update() {
    final v = widget.controller.value;
    final cursor = v.selection.baseOffset;
    List<Json> found = const [];
    var start = -1;
    if (v.selection.isValid && v.selection.isCollapsed && cursor >= 0) {
      final before = v.text.substring(0, cursor);
      final m = _active.firstMatch(before);
      if (m != null) {
        final q = m.group(1)!.toLowerCase();
        start = cursor - q.length - 1;
        found = widget.members.where((p) {
          if (p['role'] == 'guest') return false;
          final name = '${p['name'] ?? ''}'.toLowerCase();
          final email = '${p['email'] ?? ''}'.toLowerCase();
          return q.isEmpty || name.split(RegExp(r'\s+')).any((w) => w.startsWith(q)) || name.startsWith(q) || email.startsWith(q);
        }).take(5).toList();
      }
    }
    if (found.length != _matches.length || start != _atStart || !_sameIds(found)) {
      setState(() {
        _matches = found;
        _atStart = start;
        _selected = 0;
      });
    }
  }

  bool _sameIds(List<Json> other) {
    for (var i = 0; i < other.length; i++) {
      if (other[i]['user_id'] != _matches[i]['user_id']) return false;
    }
    return true;
  }

  void _pick(Json m) {
    final c = widget.controller;
    final cursor = c.selection.baseOffset;
    if (_atStart < 0 || cursor < _atStart) return;
    final insert = '@${_handle(m)} ';
    final text = c.text.replaceRange(_atStart, cursor, insert);
    c.value = TextEditingValue(text: text, selection: TextSelection.collapsed(offset: _atStart + insert.length));
    setState(() {
      _matches = const [];
      _atStart = -1;
    });
  }

  KeyEventResult _key(FocusNode node, KeyEvent e) {
    if (_matches.isEmpty || e is KeyUpEvent) return KeyEventResult.ignored;
    final k = e.logicalKey;
    if (k == LogicalKeyboardKey.arrowDown) {
      setState(() => _selected = (_selected + 1) % _matches.length);
      return KeyEventResult.handled;
    }
    if (k == LogicalKeyboardKey.arrowUp) {
      setState(() => _selected = (_selected - 1 + _matches.length) % _matches.length);
      return KeyEventResult.handled;
    }
    if (k == LogicalKeyboardKey.enter || k == LogicalKeyboardKey.tab) {
      _pick(_matches[_selected]);
      return KeyEventResult.handled;
    }
    if (k == LogicalKeyboardKey.escape) {
      setState(() => _matches = const []);
      return KeyEventResult.handled;
    }
    return KeyEventResult.ignored;
  }

  @override
  Widget build(BuildContext context) {
    final t = Theme.of(context);
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, mainAxisSize: MainAxisSize.min, children: [
      Focus(
        onKeyEvent: _key,
        child: TextField(
          controller: widget.controller,
          minLines: widget.minLines,
          maxLines: widget.maxLines,
          decoration: widget.decoration,
        ),
      ),
      if (_matches.isNotEmpty)
        Card(
          margin: const EdgeInsets.only(top: 4),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            for (var i = 0; i < _matches.length; i++)
              ListTile(
                dense: true,
                selected: i == _selected,
                selectedTileColor: t.colorScheme.primary.withValues(alpha: 0.10),
                title: Text('${_matches[i]['name'] ?? ''}'),
                subtitle: Text('${_matches[i]['email'] ?? ''}'),
                onTap: () => _pick(_matches[i]),
              ),
          ]),
        ),
    ]);
  }
}
