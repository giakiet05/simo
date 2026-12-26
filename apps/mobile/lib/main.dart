import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'app.dart';
import 'core/data.dart';
import 'core/l10n.dart';
import 'core/session.dart';
import 'ui/glyph.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // Every screen is drawn for a phone held upright.
  await SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp]);
  await IconSet.load();
  final dictionaries = await Dictionaries.load();
  final prefs = await SharedPreferences.getInstance();
  final token = await const SecureTokenStore().read();
  runApp(
    ProviderScope(
      // Retrying is left to the user and to the live updates.
      retry: (_, _) => null,
      overrides: [
        dictionariesProvider.overrideWithValue(dictionaries),
        prefsProvider.overrideWithValue(prefs),
        savedTokenProvider.overrideWithValue(token),
      ],
      child: const SimoApp(),
    ),
  );
}
