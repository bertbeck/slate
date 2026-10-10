import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/models.dart';
import '../../core/widgets.dart';
import 'project_cubit.dart';

/// One line to add anything: `Fix login #bug !high @sam 3pts +auth due:fri`.
class QuickAddBar extends StatefulWidget {
  const QuickAddBar({super.key, this.hint = 'Add an item…  try  Fix login #bug !high @sam 3pts due:fri'});
  final String hint;
  @override
  State<QuickAddBar> createState() => _QuickAddBarState();
}

class _QuickAddBarState extends State<QuickAddBar> {
  final _c = TextEditingController();
  final _focus = FocusNode();
  Timer? _debounce;
  Json? _preview;
  bool _busy = false;

  @override
  void dispose() {
    _debounce?.cancel();
    _c.dispose();
    _focus.dispose();
    super.dispose();
  }

  void _changed(String v) {
    _debounce?.cancel();
    if (v.trim().isEmpty) {
      setState(() => _preview = null);
      return;
    }
    _debounce = Timer(const Duration(milliseconds: 300), () async {
      try {
        final p = await context.read<ProjectCubit>().preview(v);
        if (mounted && _c.text == v) setState(() => _preview = p);
      } catch (_) {}
    });
  }

  Future<void> _submit() async {
    final text = _c.text.trim();
    if (text.isEmpty || _busy) return;
    setState(() => _busy = true);
    final ok = await guard(context, () async {
      await context.read<ProjectCubit>().quickAdd(text);
    });
    if (!mounted) return;
    setState(() => _busy = false);
    if (ok) {
      _c.clear();
      setState(() => _preview = null);
      _focus.requestFocus();
    }
  }

  List<Widget> _chips() {
    final p = _preview;
    if (p == null) return [];
    final parsed = asJson(p['parsed']);
    final out = <Widget>[];
    final kind = '${parsed['kind'] ?? ''}';
    if (kind.isNotEmpty) out.add(SmallChip(kindLabel(kind), color: kindColor(kind), icon: kindIcon(kind)));
    final prio = '${parsed['priority'] ?? ''}';
    if (prio.isNotEmpty) out.add(SmallChip(prio, color: priorityColor(prio), icon: Icons.flag_outlined));
    if (p['assignee_name'] != null) out.add(SmallChip('${p['assignee_name']}', icon: Icons.person_outline));
    if (parsed['points'] != null) out.add(SmallChip('${parsed['points']} pts'));
    final due = '${parsed['due'] ?? ''}';
    if (due.isNotEmpty) out.add(SmallChip(shortDate(due), icon: Icons.event_outlined));
    if (p['sprint_name'] != null) out.add(SmallChip('${p['sprint_name']}', icon: Icons.timelapse));
    for (final l in (parsed['labels'] as List? ?? [])) {
      out.add(SmallChip('+$l'));
    }
    for (final u in (p['unresolved'] as List? ?? [])) {
      out.add(SmallChip('? $u', color: Colors.red));
    }
    return out;
  }

  @override
  Widget build(BuildContext context) {
    final chips = _chips();
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      TextField(
        controller: _c,
        focusNode: _focus,
        onChanged: _changed,
        onSubmitted: (_) => _submit(),
        textInputAction: TextInputAction.done,
        decoration: InputDecoration(
          hintText: widget.hint,
          prefixIcon: const Icon(Icons.add),
          suffixIcon: _busy
              ? const Padding(padding: EdgeInsets.all(12), child: SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2)))
              : IconButton(icon: const Icon(Icons.keyboard_return), tooltip: 'Add', onPressed: _submit),
          filled: true,
        ),
      ),
      if (chips.isNotEmpty) Padding(padding: const EdgeInsets.only(top: 6), child: Wrap(spacing: 6, runSpacing: 4, children: chips)),
    ]);
  }
}
