import 'package:equatable/equatable.dart';
import 'package:flutter_bloc/flutter_bloc.dart';

import '../../core/api_client.dart';
import '../../core/models.dart';

enum AuthStatus { unknown, signedOut, signedIn }

class AuthState extends Equatable {
  const AuthState({this.status = AuthStatus.unknown, this.user, this.workspaces = const []});
  final AuthStatus status;
  final Json? user;
  final List<Json> workspaces;

  String get name => '${user?['name'] ?? ''}';
  String get email => '${user?['email'] ?? ''}';

  @override
  List<Object?> get props => [status, user, workspaces];
}

class AuthCubit extends Cubit<AuthState> {
  AuthCubit(this.api) : super(const AuthState()) {
    api.onUnauthorized = () {
      if (state.status == AuthStatus.signedIn) signOutLocal();
    };
  }

  final ApiClient api;

  Future<void> bootstrap() async {
    if (!api.hasToken) {
      emit(const AuthState(status: AuthStatus.signedOut));
      return;
    }
    await refresh();
  }

  /// Loads the signed-in user. A saved sign-in is only dropped when the server
  /// says it is invalid (401); if the API is simply unreachable we keep the
  /// token and retry, so starting the app before the server never logs you out.
  Future<void> refresh() async {
    for (var attempt = 0; attempt < 6; attempt++) {
      try {
        final me = asJson(await api.get('/me'));
        // The server renews the token on every open (sliding 30 days).
        final fresh = me['token'];
        if (fresh is String && fresh.isNotEmpty) await api.setToken(fresh);
        emit(AuthState(status: AuthStatus.signedIn, user: asJson(me['user']), workspaces: asList(me['workspaces'])));
        return;
      } on ApiException catch (e) {
        if (e.status == 401) {
          await signOutLocal();
          return;
        }
        if (state.status == AuthStatus.signedIn) return; // keep what we have
        await Future<void>.delayed(Duration(milliseconds: 500 * (attempt + 1)));
      }
    }
    if (state.status == AuthStatus.unknown) emit(const AuthState(status: AuthStatus.signedOut));
  }

  /// Asks for a sign-in link; returns the dev link when the server includes one.
  Future<String?> requestLink(String email, {String? next}) async {
    final r = asJson(await api.post('/auth/magic-link', {'email': email, if (next != null) 'next': next}));
    return r['dev_link'] as String?;
  }

  Future<void> verify(String token) async {
    final r = asJson(await api.post('/auth/verify', {'token': token}));
    await api.setToken('${r['token']}');
    await refresh();
  }

  Future<void> signOut() async {
    try {
      await api.post('/auth/logout');
    } catch (_) {}
    await signOutLocal();
  }

  Future<void> signOutLocal() async {
    await api.setToken(null);
    emit(const AuthState(status: AuthStatus.signedOut));
  }

  Future<void> updateProfile(Json patch) async {
    await api.patch('/me', patch);
    await refresh();
  }
}
