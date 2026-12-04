import 'dart:async';

import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../core/api_client.dart';
import '../core/plugins.dart';
import '../features/auth/auth_cubit.dart';
import '../features/auth/auth_pages.dart';
import '../features/dashboard/calendar_page.dart';
import '../features/sprints/sprints_page.dart';
import '../features/dashboard/dashboard_page.dart';
import '../features/dashboard/my_work_page.dart';
import '../features/intake/intake_page.dart';
import '../features/items/item_page.dart';
import '../features/projects/project_page.dart';
import '../features/projects/projects_page.dart';
import '../features/search/notifications_page.dart';
import '../features/search/search_page.dart';
import '../features/workspace/new_workspace_page.dart';
import '../features/workspace/people_page.dart';
import '../features/workspace/settings_page.dart';
import '../features/workspace/shell.dart';

class _Refresh extends ChangeNotifier {
  _Refresh(Stream<dynamic> s) {
    _sub = s.listen((_) => notifyListeners());
  }
  late final StreamSubscription<dynamic> _sub;
  @override
  void dispose() {
    _sub.cancel();
    super.dispose();
  }
}

bool _isPublic(String path) =>
    path == '/signin' || path == '/auth/verify' || path == '/invite' || path.startsWith('/intake/');

GoRouter buildRouter(AuthCubit auth, ApiClient api) {
  return GoRouter(
    initialLocation: '/',
    refreshListenable: _Refresh(auth.stream),
    redirect: (context, state) {
      final s = auth.state.status;
      final path = state.uri.path;
      // Sign-in state is still loading: show the splash, but remember where the person was
      // going so a shared link (/intake/..., /invite?..., /w/acme/i/BAG-1) is not lost.
      if (s == AuthStatus.unknown) {
        if (path == '/splash') return null;
        if (path.startsWith('/intake/')) return null; // the public form needs no sign-in at all
        final from = path == '/' ? '' : '?from=${Uri.encodeQueryComponent(state.uri.toString())}';
        return '/splash$from';
      }
      final splashFrom = path == '/splash' ? state.uri.queryParameters['from'] : null;
      if (s == AuthStatus.signedOut) {
        if (_isPublic(path)) return null;
        if (splashFrom != null && splashFrom.isNotEmpty && _isPublic(Uri.parse(splashFrom).path)) return splashFrom;
        final target = splashFrom ?? (path == '/' || path == '/splash' ? '' : state.uri.toString());
        return target.isEmpty ? '/signin' : '/signin?from=${Uri.encodeQueryComponent(target)}';
      }
      // signed in
      if (path == '/splash') return splashFrom != null && splashFrom.isNotEmpty ? splashFrom : '/';
      if (path == '/signin') return '/';
      if (path == '/') {
        final ws = auth.state.workspaces;
        if (ws.isEmpty) return '/new-workspace';
        final last = api.lastWorkspace;
        final slugs = ws.map((w) => '${w['slug']}').toList();
        return '/w/${last != null && slugs.contains(last) ? last : slugs.first}';
      }
      return null;
    },
    routes: [
      GoRoute(path: '/splash', builder: (_, __) => const SplashPage()),
      GoRoute(path: '/', builder: (_, __) => const SplashPage()),
      GoRoute(path: '/signin', builder: (_, s) => SignInPage(from: s.uri.queryParameters['from'])),
      GoRoute(path: '/auth/verify', builder: (_, s) => VerifyPage(token: s.uri.queryParameters['token'] ?? '')),
      GoRoute(path: '/invite', builder: (_, s) => InvitePage(token: s.uri.queryParameters['token'] ?? '')),
      GoRoute(path: '/intake/:token', builder: (_, s) => IntakePage(token: s.pathParameters['token']!)),
      GoRoute(path: '/new-workspace', builder: (_, __) => const NewWorkspacePage()),
      ShellRoute(
        builder: (context, state, child) => WorkspaceShell(slug: state.pathParameters['ws']!, child: child),
        routes: [
          GoRoute(path: '/w/:ws', builder: (_, s) => MyWorkPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/dashboard', builder: (_, s) => DashboardPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/sprints', builder: (_, s) => SprintsPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/calendar', builder: (_, s) => CalendarPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/search', builder: (_, s) => SearchPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/notifications', builder: (_, s) => NotificationsPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/people', builder: (_, s) => PeoplePage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/settings', builder: (_, s) => SettingsPage(slug: s.pathParameters['ws']!)),
          GoRoute(path: '/w/:ws/projects', builder: (_, s) => ProjectsPage(slug: s.pathParameters['ws']!)),
          GoRoute(
            path: '/w/:ws/p/:key',
            redirect: (_, s) => '/w/${s.pathParameters['ws']}/p/${s.pathParameters['key']}/board',
          ),
          GoRoute(
            path: '/w/:ws/p/:key/:tab',
            builder: (_, s) => ProjectPage(
              slug: s.pathParameters['ws']!,
              projectKey: s.pathParameters['key']!,
              tab: s.pathParameters['tab']!,
              openCreate: s.uri.queryParameters['new'] == '1',
            ),
          ),
          GoRoute(path: '/w/:ws/i/:ik', builder: (_, s) => ItemPage(slug: s.pathParameters['ws']!, itemKey: s.pathParameters['ik']!)),
          GoRoute(
            path: '/w/:ws/x/:plugin/:entry',
            builder: (_, s) => PluginPage(slug: s.pathParameters['ws']!, pluginId: s.pathParameters['plugin']!, entryId: s.pathParameters['entry']!),
          ),
        ],
      ),
    ],
    errorBuilder: (_, s) => Scaffold(body: Center(child: Text('Page not found: ${s.uri}'))),
  );
}
