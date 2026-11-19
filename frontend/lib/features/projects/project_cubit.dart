import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';

class ProjectState extends Equatable {
  const ProjectState({this.loading = true, this.error, this.project = const {}, this.items = const []});
  final bool loading;
  final String? error;
  final Json project;
  final List<Item> items;

  String get key => '${project['key'] ?? ''}';
  String get name => '${project['name'] ?? ''}';
  String get pointsScale => '${asJson(project['settings'])['points_scale'] ?? 'fibonacci'}';
  bool get verificationRequired => asJson(project['settings'])['verification_required'] == true;
  List<String> get sections => (project['sections'] as List? ?? []).map((e) => '$e').toList();
  List<int> get pointOptions => switch (pointsScale) {
        'fibonacci' => [1, 2, 3, 5, 8, 13, 21],
        'linear' => [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],
        'hours' => [4, 8],
        _ => [],
      };

  List<Item> byStatus(String s) {
    final l = items.where((i) => i.status == s && i.kind != 'goal').toList();
    l.sort((a, b) => a.position.compareTo(b.position));
    return l;
  }

  @override
  List<Object?> get props => [loading, error, project, items];
}

/// Items of one project (everything except inbox/declined), with optimistic moves.
class ProjectCubit extends Cubit<ProjectState> {
  ProjectCubit(this.api, this.ws, this.keyRef) : super(const ProjectState()) {
    load();
  }

  final ApiClient api;
  final String ws;
  final String keyRef;

  String get base => '/workspaces/$ws/projects/$keyRef';

  Future<void> load({bool quiet = false}) async {
    if (!quiet) emit(ProjectState(loading: true, project: state.project, items: state.items));
    try {
      final project = asJson(await api.get(base));
      final all = <Item>[];
      var page = 1;
      while (page <= 25) {
        final r = asJson(await api.get('$base/items', query: {'page': page, 'page_size': 200}));
        all.addAll(asItems(r['data']));
        final totalPages = ((r['page'] as Map?)?['total_pages'] as num?)?.toInt() ?? 1;
        if (page >= totalPages) break;
        page++;
      }
      if (!isClosed) emit(ProjectState(loading: false, project: project, items: all));
    } on ApiException catch (e) {
      if (!isClosed) emit(ProjectState(loading: false, error: e.message, project: state.project, items: state.items));
    }
  }

  void _replace(Item updated) {
    final list = [...state.items];
    final i = list.indexWhere((x) => x.key == updated.key);
    if (i >= 0) {
      list[i] = updated;
    } else {
      list.add(updated);
    }
    emit(ProjectState(loading: false, project: state.project, items: list));
  }

  /// Optimistic status move; falls back to a reload if the server refuses.
  Future<void> move(Item it, String status, {int? index}) async {
    final prev = state;
    final j = Map<String, dynamic>.from(it.j)..['status'] = status;
    _replace(Item(j));
    try {
      final r = await api.post('/workspaces/$ws/items/${it.key}/move', {'status': status, if (index != null) 'index': index});
      await load(quiet: true);
      if (r == null) return;
    } on ApiException {
      emit(prev);
      rethrow;
    }
  }

  Future<Item> patch(String itemKey, Json patch) async {
    final r = Item(asJson(await api.patch('/workspaces/$ws/items/$itemKey', patch)));
    _replace(r);
    return r;
  }

  Future<Json> quickAdd(String text) async {
    final r = asJson(await api.post('$base/items/quick', {'text': text}));
    await load(quiet: true);
    return r;
  }

  Future<Json> preview(String text) async => asJson(await api.post('$base/items/quick', {'text': text, 'dry_run': true}));

  Future<Item> create(Json body) async {
    final r = Item(asJson(await api.post('$base/items', body)));
    await load(quiet: true);
    return r;
  }

  Future<void> bulk(List<String> keys, Json patch) async {
    await api.post('$base/items/bulk', {'keys': keys, 'patch': patch});
    await load(quiet: true);
  }
}
