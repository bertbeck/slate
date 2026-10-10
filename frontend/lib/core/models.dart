import 'package:flutter/material.dart';

typedef Json = Map<String, dynamic>;

Json asJson(dynamic v) => v is Map ? Map<String, dynamic>.from(v) : <String, dynamic>{};
List<Json> asList(dynamic v) => v is List ? v.map(asJson).toList() : <Json>[];

const kinds = ['task', 'bug', 'feature', 'goal', 'suggestion', 'issue', 'deficiency'];
const statuses = ['backlog', 'todo', 'doing', 'review', 'done'];
const boardStatuses = ['todo', 'doing', 'review', 'done'];
const priorities = ['urgent', 'high', 'medium', 'low'];
const severities = ['s1', 's2', 's3', 's4'];

String statusLabel(String s) => switch (s) {
      'backlog' => 'Backlog',
      'todo' => 'To do',
      'doing' => 'Doing',
      'review' => 'Review',
      'done' => 'Done',
      _ => s,
    };

String kindLabel(String k) => k.isEmpty ? k : k[0].toUpperCase() + k.substring(1);

IconData kindIcon(String k) => switch (k) {
      'bug' => Icons.bug_report_outlined,
      'feature' => Icons.auto_awesome_outlined,
      'goal' => Icons.flag_outlined,
      'suggestion' => Icons.lightbulb_outline,
      'issue' => Icons.error_outline,
      'deficiency' => Icons.build_outlined,
      _ => Icons.check_circle_outline,
    };

Color kindColor(String k) => switch (k) {
      'bug' => const Color(0xFFDC2626),
      'feature' => const Color(0xFF7C3AED),
      'goal' => const Color(0xFF0D9488),
      'suggestion' => const Color(0xFFD97706),
      'issue' => const Color(0xFFEA580C),
      'deficiency' => const Color(0xFF64748B),
      _ => const Color(0xFF2563EB),
    };

Color priorityColor(String p) => switch (p) {
      'urgent' => const Color(0xFFDC2626),
      'high' => const Color(0xFFEA580C),
      'medium' => const Color(0xFFCA8A04),
      _ => const Color(0xFF94A3B8),
    };

class Person {
  Person(this.id, this.name, this.email);
  final String id;
  final String name;
  final String email;

  static Person? from(dynamic v) {
    if (v is! Map) return null;
    return Person('${v['id']}', '${v['name'] ?? ''}', '${v['email'] ?? ''}');
  }

  String get initials {
    final parts = name.trim().split(RegExp(r'\s+')).where((p) => p.isNotEmpty).toList();
    if (parts.isEmpty) return '?';
    if (parts.length == 1) return parts[0][0].toUpperCase();
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
}

class Item {
  Item(this.j);
  final Json j;

  String get id => '${j['id']}';
  String get key => '${j['key']}';
  String get projectKey => '${j['project_key'] ?? ''}';
  String get kind => '${j['kind'] ?? 'task'}';
  String get title => '${j['title'] ?? ''}';
  String get description => '${j['description'] ?? ''}';
  String get status => '${j['status'] ?? 'backlog'}';
  bool get blocked => j['blocked'] == true;
  String get blockedReason => '${j['blocked_reason'] ?? ''}';
  bool get needsVerification => j['needs_verification'] == true;
  bool get verified => j['verified_by'] != null;
  String get priority => '${j['priority'] ?? 'medium'}';
  int? get points => j['points'] is num ? (j['points'] as num).toInt() : null;
  String get severity => '${j['severity'] ?? ''}';
  Person? get assignee => Person.from(j['assignee']);
  Person? get reporter => Person.from(j['reporter']);
  String? get sprintId => j['sprint_id'] as String?;
  String get sprintName => '${j['sprint_name'] ?? ''}';
  String get parentKey => '${j['parent_key'] ?? ''}';
  String? get dueDate => j['due_date'] as String?;
  int get votes => (j['votes'] as num?)?.toInt() ?? 0;
  String get triage => '${j['triage'] ?? 'none'}';
  String get source => '${j['source'] ?? 'app'}';
  double get position => (j['position'] as num?)?.toDouble() ?? 0;
  int get childCount => (j['child_count'] as num?)?.toInt() ?? 0;
  int get childDone => (j['child_done'] as num?)?.toInt() ?? 0;
  List<String> get labels => asList(j['labels']).map((l) => '${l['name']}').toList();
  Json? get progress => j['progress'] is Map ? asJson(j['progress']) : null;
  bool get overdue {
    final d = dueDate;
    if (d == null || status == 'done') return false;
    final due = DateTime.tryParse(d);
    if (due == null) return false;
    final now = DateTime.now();
    return due.isBefore(DateTime(now.year, now.month, now.day));
  }
}

List<Item> asItems(dynamic v) => asList(v).map(Item.new).toList();
