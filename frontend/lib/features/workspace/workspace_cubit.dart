import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';

class WorkspaceState extends Equatable {
  const WorkspaceState({
    this.loading = true,
    this.error,
    this.workspace = const {},
    this.projects = const [],
    this.members = const [],
    this.unread = 0,
    this.plugins = const [],
  });
  final bool loading;
  final String? error;
  final Json workspace;
  final List<Json> projects;
  final List<Json> members;
  final int unread;

  /// Plugins the server has enabled: [{id, name, version, ui, settings}].
  final List<Json> plugins;

  String get role => '${workspace['role'] ?? 'guest'}';
  bool get isAdmin => role == 'owner' || role == 'admin';
  bool get isGuest => role == 'guest';
  bool get canWrite => role != 'guest';
  String get name => '${workspace['name'] ?? ''}';

  @override
  List<Object?> get props => [loading, error, workspace, projects, members, unread, plugins];
}

/// Everything that is true for the whole workspace: projects, people, bell count.
class WorkspaceCubit extends Cubit<WorkspaceState> {
  WorkspaceCubit(this.api, this.slug) : super(const WorkspaceState()) {
    load();
  }

  final ApiClient api;
  final String slug;

  String get base => '/workspaces/$slug';

  Future<void> load() async {
    try {
      final ws = asJson(await api.get(base));
      final projects = asList(asJson(await api.get('$base/projects', query: {'page_size': 200}))['data']);
      final members = asList(asJson(await api.get('$base/members', query: {'page_size': 200}))['data']);
      var unread = state.unread;
      try {
        final n = asJson(await api.get('/me/notifications', query: {'unread': 'true', 'page_size': 1}));
        unread = ((n['page'] as Map?)?['total'] as num?)?.toInt() ?? unread;
      } catch (_) {}
      var plugins = state.plugins;
      try {
        plugins = asList(asJson(await api.get('$base/plugins'))['data']);
      } on ApiException {
        plugins = const []; // 404 when the server runs with no plugins
      }
      await api.setLastWorkspace(slug);
      if (!isClosed) {
        emit(WorkspaceState(loading: false, workspace: ws, projects: projects, members: members, unread: unread, plugins: plugins));
      }
    } on ApiException catch (e) {
      if (!isClosed) emit(WorkspaceState(loading: false, error: e.message));
    }
  }

  Future<void> refreshUnread() async {
    try {
      final n = asJson(await api.get('/me/notifications', query: {'unread': 'true', 'page_size': 1}));
      final total = ((n['page'] as Map?)?['total'] as num?)?.toInt() ?? 0;
      emit(WorkspaceState(
          loading: false,
          workspace: state.workspace,
          projects: state.projects,
          members: state.members,
          unread: total,
          plugins: state.plugins));
    } catch (_) {}
  }

  Json? project(String key) {
    for (final p in state.projects) {
      if ('${p['key']}'.toLowerCase() == key.toLowerCase()) return p;
    }
    return null;
  }

  Future<Json> createProject(String name, String key, {String? color}) async {
    final r = asJson(await api.post('$base/projects', {'name': name, 'key': key, if (color != null) 'color': color}));
    await load();
    return r;
  }
}
