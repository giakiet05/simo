/// Build settings, given with `--dart-define` or `--dart-define-from-file`.
abstract final class Config {
  /// Address of the server. The default is the computer running the Android emulator.
  static const apiUrl = String.fromEnvironment('API_URL', defaultValue: 'http://10.0.2.2:8080');

  /// Public OAuth client ID of the server, which Google puts into the ID token.
  static const googleServerClientId = String.fromEnvironment('GOOGLE_SERVER_CLIENT_ID');

  /// Shows the sign-in without Google. The server must allow it too.
  static const devLogin = bool.fromEnvironment('DEV_LOGIN');

  /// Version shown in the app. Keep in step with pubspec.yaml; a test compares them.
  static const version = '0.1.10';

  /// Enables in-app APK updates on the direct (sideload) flavor. Always false on Play Store builds.
  static const selfUpdate = bool.fromEnvironment('SELF_UPDATE');

  /// Public GitHub repository that hosts release APKs.
  static const releaseRepo = String.fromEnvironment('RELEASE_REPO', defaultValue: 'giakiet05/simo');
}
