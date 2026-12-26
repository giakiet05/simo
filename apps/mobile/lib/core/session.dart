import 'dart:developer';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Keeps the session token in the phone's secure storage.
abstract interface class TokenStore {
  /// Returns the saved token, or null.
  Future<String?> read();

  /// Saves a token; null removes it.
  Future<void> write(String? token);
}

/// The real [TokenStore], encrypted with a key of the Android Keystore.
class SecureTokenStore implements TokenStore {
  /// Creates the store.
  const SecureTokenStore();

  static const _storage = FlutterSecureStorage();
  static const _key = 'session_token';

  @override
  Future<String?> read() async {
    try {
      return await _storage.read(key: _key);
    } on PlatformException catch (error) {
      // The key is lost when Android restores the app on another phone. Signing in again fixes it.
      log('Cannot read the saved session', name: 'session', error: error);
      return null;
    }
  }

  @override
  Future<void> write(String? token) => token == null ? _storage.delete(key: _key) : _storage.write(key: _key, value: token);
}

/// Small settings and the offline copy of the data. Set in main.
final prefsProvider = Provider<SharedPreferences>((ref) => throw UnimplementedError('Set in main'));

/// Where the token is saved.
final tokenStoreProvider = Provider<TokenStore>((ref) => const SecureTokenStore());

/// Token found when the app started. Set in main.
final savedTokenProvider = Provider<String?>((ref) => null);

/// The current session token, or null when signed out.
class Session extends Notifier<String?> {
  @override
  String? build() => ref.read(savedTokenProvider);

  /// Whether the last session ended by itself and not because the user signed out.
  bool expired = false;

  /// Starts a session.
  Future<void> start(String token) async {
    expired = false;
    await ref.read(tokenStoreProvider).write(token);
    state = token;
  }

  /// Ends the session and removes the user's data from the phone.
  Future<void> end({bool expired = false}) async {
    if (state == null) return;
    this.expired = expired;
    state = null;
    await ref.read(tokenStoreProvider).write(null);
    await ref.read(cacheProvider).clear();
  }
}

/// Provides the session.
final sessionProvider = NotifierProvider<Session, String?>(Session.new);

/// Copies of the last answers, shown while offline.
class Cache {
  /// Creates a cache on top of the preferences.
  const Cache(this._prefs);

  static const _prefix = 'cache:';
  static const _time = 'cache_time';

  final SharedPreferences _prefs;

  /// Returns the saved answer of a path.
  String? read(String path) => _prefs.getString('$_prefix$path');

  /// Saves an answer.
  Future<void> write(String path, String json) async {
    await _prefs.setString('$_prefix$path', json);
    await _prefs.setString(_time, DateTime.now().toUtc().toIso8601String());
  }

  /// When data was last loaded, as an instant.
  String? get savedAt => _prefs.getString(_time);

  /// Forgets everything.
  Future<void> clear() => _remove('cache');

  /// Forgets a path, whatever its query.
  Future<void> forget(String path) => _remove('$_prefix$path');

  Future<void> _remove(String start) async {
    for (final key in _prefs.getKeys().where((key) => key.startsWith(start)).toList()) {
      await _prefs.remove(key);
    }
  }
}

/// Provides the offline copy.
final cacheProvider = Provider((ref) => Cache(ref.watch(prefsProvider)));
