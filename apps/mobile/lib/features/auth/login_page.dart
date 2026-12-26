import 'dart:async';
import 'dart:developer';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:google_sign_in/google_sign_in.dart';

import '../../core/api.dart';
import '../../core/changes.dart';
import '../../core/config.dart';
import '../../core/data.dart';
import '../../core/models.dart';
import '../../core/session.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';

/// Asks Google for an ID token. Returns null when the user closed the dialog. Tests replace it.
final googleTokenProvider = Provider<Future<String?> Function()>((ref) {
  Future<void>? ready;
  return () async {
    final google = GoogleSignIn.instance;
    try {
      await (ready ??= google.initialize(serverClientId: Config.googleServerClientId));
      return (await google.authenticate()).authentication.idToken;
    } on GoogleSignInException catch (error) {
      if (error.code == GoogleSignInExceptionCode.canceled) return null;
      rethrow;
    }
  };
});

/// Reads the IANA name of the phone's time zone.
Future<String?> _timezone() async {
  try {
    return await const MethodChannel('simo/device').invokeMethod<String>('timezone');
  } on MissingPluginException {
    return null;
  }
}

/// The screen for signed-out users.
class LoginPage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const LoginPage({super.key});

  @override
  ConsumerState<LoginPage> createState() => _LoginPageState();
}

class _LoginPageState extends ConsumerState<LoginPage> {
  final _email = TextEditingController(text: 'demo@example.test');
  String? _problem;

  @override
  void initState() {
    super.initState();
    if (ref.read(sessionProvider.notifier).expired) _problem = ref.read(l10nProvider).t('auth.expired');
  }

  @override
  void dispose() {
    _email.dispose();
    super.dispose();
  }

  Future<void> _google() async {
    final failed = ref.read(l10nProvider).t('auth.failed');
    try {
      final token = await ref.read(googleTokenProvider)();
      if (token != null) await _signIn(token);
    } on GoogleSignInException catch (error) {
      log('Google sign-in failed', name: 'auth', error: error);
      if (mounted) setState(() => _problem = failed);
    }
  }

  Future<void> _signIn(String idToken) async {
    final l = ref.read(l10nProvider);
    final api = ref.read(apiProvider);
    final session = ref.read(sessionProvider.notifier);
    setState(() => _problem = null);
    try {
      final data = (await api.post('/auth/google', {'id_token': idToken, 'platform': 'mobile'})).data as Json;
      await session.start(data['token'] as String);
      if (data['is_new'] == true) {
        final zone = await _timezone();
        await api.patch('/me', {'language': l.language, 'timezone': ?zone});
        ref.read(revisionProvider.notifier).bump();
      }
    } on Exception catch (error) {
      if (error is! ApiError && error is! OfflineError) rethrow;
      if (mounted) setState(() => _problem = error is OfflineError ? l.t('net.offline') : errorText(error, l));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return AnnotatedRegion(
      value: lightStatusBar,
      child: Scaffold(
        backgroundColor: Palette.brand,
        body: Column(
          children: [
            Expanded(
              child: SafeArea(
                bottom: false,
                child: Center(
                  child: SingleChildScrollView(
                    child: Column(
                      children: [
                        const Logo(size: 116),
                        const SizedBox(height: 20),
                        Text('Simo', style: Styles.hero.copyWith(color: Colors.white)),
                        const SizedBox(height: 4),
                        Text(l.t('app.tagline'), style: Styles.body.copyWith(color: Colors.white)),
                      ],
                    ),
                  ),
                ),
              ),
            ),
            Container(
              width: double.infinity,
              decoration: const BoxDecoration(
                color: Colors.white,
                borderRadius: BorderRadius.vertical(top: Radius.circular(32)),
              ),
              child: SafeArea(
                top: false,
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(24, 30, 24, 26),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (_problem case final problem?) ...[
                        Text(
                          problem,
                          textAlign: TextAlign.center,
                          style: Styles.section.copyWith(color: Palette.error),
                        ),
                        const SizedBox(height: 16),
                      ],
                      if (Config.googleServerClientId.isNotEmpty) MainButton(l.t('auth.google'), height: 56, onPressed: _google),
                      if (Config.devLogin) ...[
                        const SizedBox(height: 16),
                        TextBox(label: 'Email', controller: _email, keyboard: TextInputType.emailAddress),
                        const SizedBox(height: 12),
                        MainButton(l.t('auth.dev'), kind: ButtonKind.soft, onPressed: () => _signIn('dev:${_email.text.trim()}')),
                      ],
                    ],
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
