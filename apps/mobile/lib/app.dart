import 'package:flutter/material.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'core/data.dart';
import 'core/session.dart';
import 'features/auth/login_page.dart';
import 'features/shell/shell.dart';
import 'ui/theme.dart';
import 'ui/toast.dart';

/// The app: the sign-in screen or the tabs.
class SimoApp extends ConsumerWidget {
  /// Creates the app.
  const SimoApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final signedIn = ref.watch(sessionProvider.select((token) => token != null));
    return MaterialApp(
      // A new key drops every open screen when the user signs in or out.
      key: ValueKey(signedIn),
      title: 'Simo',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(),
      locale: Locale(ref.watch(l10nProvider.select((l) => l.language))),
      supportedLocales: const [Locale('vi'), Locale('en')],
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      builder: (_, child) => ToastHost(child: child!),
      home: signedIn ? const Shell() : const LoginPage(),
    );
  }
}
