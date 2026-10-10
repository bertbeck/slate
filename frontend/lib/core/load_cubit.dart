import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import 'api_client.dart';

/// Generic async state: loading / error / data.
class Loaded<T> extends Equatable {
  const Loaded({this.loading = false, this.error, this.data});
  final bool loading;
  final String? error;
  final T? data;

  @override
  List<Object?> get props => [loading, error, data];
}

/// One cubit for every read-mostly screen. Mutations call the API and then [load].
class LoadCubit<T> extends Cubit<Loaded<T>> {
  LoadCubit(this._loader) : super(Loaded<T>(loading: true)) {
    load();
  }

  final Future<T> Function() _loader;

  Future<void> load({bool quiet = false}) async {
    if (!quiet || state.data == null) emit(Loaded<T>(loading: true, data: state.data));
    try {
      final d = await _loader();
      if (!isClosed) emit(Loaded<T>(data: d));
    } on ApiException catch (e) {
      if (!isClosed) emit(Loaded<T>(error: e.message, data: state.data));
    } catch (e) {
      if (!isClosed) emit(Loaded<T>(error: 'Something went wrong. Try again.', data: state.data));
    }
  }
}
