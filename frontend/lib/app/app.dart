import 'package:flutter/material.dart';
import 'package:flutter_bloc/flutter_bloc.dart';
import 'package:go_router/go_router.dart';

import '../core/api_client.dart';
import '../core/theme_mode.dart';
import '../features/auth/auth_cubit.dart';
import 'router.dart';
import 'theme.dart';

class SlateApp extends StatefulWidget {
  const SlateApp({super.key, required this.api});
  final ApiClient api;
  @override
  State<SlateApp> createState() => _SlateAppState();
}

class _SlateAppState extends State<SlateApp> {
  late final AuthCubit _auth = AuthCubit(widget.api)..bootstrap();
  late final GoRouter _router = buildRouter(_auth, widget.api);

  @override
  void dispose() {
    _auth.close();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return RepositoryProvider<ApiClient>.value(
      value: widget.api,
      child: BlocProvider<AuthCubit>.value(
        value: _auth,
        child: ValueListenableBuilder<ThemeMode>(
          valueListenable: themeMode,
          builder: (context, mode, _) => MaterialApp.router(
            title: 'Slate',
            debugShowCheckedModeBanner: false,
            theme: buildTheme(Brightness.light),
            darkTheme: buildTheme(Brightness.dark),
            themeMode: mode,
            routerConfig: _router,
          ),
        ),
      ),
    );
  }
}
