import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import 'config.dart';

const _deviceChannel = MethodChannel('simo/device');

/// Metadata of a newer release available on GitHub Releases.
class UpdateInfo {
  /// Creates an update descriptor.
  const UpdateInfo({required this.version, required this.downloadUrl, this.notes = ''});

  /// Semantic version without leading "v", e.g. "0.1.7".
  final String version;

  /// Direct HTTPS URL to the matching APK asset.
  final String downloadUrl;

  /// Release notes text, if any.
  final String notes;
}

/// Lifecycle phases of the in-app updater.
enum UpdatePhase { idle, checking, available, upToDate, downloading, permissionNeeded, error }

/// Current state of the in-app updater.
class UpdateState {
  /// Creates an immutable update state.
  const UpdateState({this.phase = UpdatePhase.idle, this.info, this.progress = 0, this.dismissed = false});

  /// Current phase.
  final UpdatePhase phase;

  /// Release metadata when an update has been found.
  final UpdateInfo? info;

  /// Download progress in [0.0, 1.0].
  final double progress;

  /// Whether the user dismissed the overview banner for this session.
  final bool dismissed;

  /// Returns a copy with selected fields replaced.
  UpdateState copyWith({UpdatePhase? phase, UpdateInfo? info, double? progress, bool? dismissed}) => UpdateState(
    phase: phase ?? this.phase,
    info: info ?? this.info,
    progress: progress ?? this.progress,
    dismissed: dismissed ?? this.dismissed,
  );
}

/// Compares two semantic version strings (ignoring leading "v" and build metadata).
/// Returns true only when [latest] is strictly newer than [current].
bool isNewerVersion(String latest, String current) {
  List<int> parse(String value) {
    final cleaned = value.trim().replaceFirst(RegExp(r'^[vV]'), '').split('+').first.split('-').first;
    final parts = cleaned.split('.').map((part) => int.tryParse(part) ?? 0).toList();
    while (parts.length < 3) {
      parts.add(0);
    }
    return parts;
  }

  final a = parse(latest);
  final b = parse(current);
  final length = a.length > b.length ? a.length : b.length;
  for (var i = 0; i < length; i++) {
    final x = i < a.length ? a[i] : 0;
    final y = i < b.length ? b[i] : 0;
    if (x != y) return x > y;
  }
  return false;
}

/// Selects the APK download URL best matching [abi] from GitHub Release assets.
String? pickApkUrl(List<Map<String, Object?>> assets, String abi) {
  final apks = assets.where((asset) {
    final name = (asset['name'] as String? ?? '').toLowerCase();
    final url = asset['browser_download_url'] as String? ?? '';
    return name.endsWith('.apk') && url.isNotEmpty;
  }).toList();
  if (apks.isEmpty) return null;

  final normalized = abi.toLowerCase();
  for (final asset in apks) {
    if ((asset['name'] as String).toLowerCase().contains(normalized)) {
      return asset['browser_download_url'] as String;
    }
  }
  for (final asset in apks) {
    if ((asset['name'] as String).toLowerCase().contains('arm64-v8a')) {
      return asset['browser_download_url'] as String;
    }
  }
  return apks.first['browser_download_url'] as String;
}

/// Checks GitHub Releases, downloads the matching split APK, and launches the Android installer.
class UpdateController extends Notifier<UpdateState> {
  String? _downloadedPath;
  bool _checkedOnce = false;

  @override
  UpdateState build() {
    if (Config.selfUpdate && !_checkedOnce) {
      _checkedOnce = true;
      Future.microtask(() => check());
    }
    return const UpdateState();
  }

  /// Checks GitHub Releases for a version newer than [Config.version].
  Future<void> check({bool manual = false}) async {
    if (!Config.selfUpdate) return;
    if (state.phase == UpdatePhase.downloading) return;
    if (manual) state = state.copyWith(phase: UpdatePhase.checking, dismissed: false);
    try {
      final abi = await _deviceChannel.invokeMethod<String>('abi') ?? 'arm64-v8a';
      final uri = Uri.https('api.github.com', '/repos/${Config.releaseRepo}/releases/latest');
      final response = await http.get(uri, headers: {'Accept': 'application/vnd.github+json', 'User-Agent': 'Simo/${Config.version}'});
      if (response.statusCode != 200) {
        if (manual) state = state.copyWith(phase: UpdatePhase.error);
        return;
      }
      final body = jsonDecode(response.body) as Map<String, Object?>;
      final tag = (body['tag_name'] as String? ?? '').trim();
      final version = tag.replaceFirst(RegExp(r'^[vV]'), '');
      if (version.isEmpty || !isNewerVersion(version, Config.version)) {
        if (manual) state = const UpdateState(phase: UpdatePhase.upToDate);
        return;
      }
      final rawAssets = (body['assets'] as List<Object?>? ?? const []).whereType<Map<String, Object?>>().toList();
      final url = pickApkUrl(rawAssets, abi);
      if (url == null) {
        if (manual) state = const UpdateState(phase: UpdatePhase.upToDate);
        return;
      }
      state = UpdateState(
        phase: UpdatePhase.available,
        info: UpdateInfo(version: version, downloadUrl: url, notes: body['body'] as String? ?? ''),
      );
    } on Object {
      if (manual) state = state.copyWith(phase: UpdatePhase.error);
    }
  }

  /// Downloads the release APK with progress updates and opens the Android installer.
  Future<void> install() async {
    final info = state.info;
    if (!Config.selfUpdate || info == null || state.phase == UpdatePhase.downloading) return;

    // If the APK was already downloaded and the user just granted install permission, install directly.
    if (_downloadedPath != null && File(_downloadedPath!).existsSync()) {
      await _launchInstaller(_downloadedPath!);
      return;
    }

    state = state.copyWith(phase: UpdatePhase.downloading, progress: 0);
    final client = http.Client();
    try {
      final cacheDir = await _deviceChannel.invokeMethod<String>('cacheDir');
      if (cacheDir == null || cacheDir.isEmpty) {
        state = state.copyWith(phase: UpdatePhase.error);
        return;
      }
      final updatesDir = Directory('$cacheDir/updates');
      if (!updatesDir.existsSync()) updatesDir.createSync(recursive: true);
      final file = File('${updatesDir.path}/simo-${info.version}.apk');
      final request = http.Request('GET', Uri.parse(info.downloadUrl))..headers['User-Agent'] = 'Simo/${Config.version}';
      final streamed = await client.send(request);
      if (streamed.statusCode != 200) {
        state = state.copyWith(phase: UpdatePhase.error);
        return;
      }
      final total = streamed.contentLength ?? 0;
      var received = 0;
      final sink = file.openWrite();
      try {
        await for (final chunk in streamed.stream) {
          sink.add(chunk);
          received += chunk.length;
          if (total > 0) {
            state = state.copyWith(phase: UpdatePhase.downloading, progress: (received / total).clamp(0.0, 1.0));
          }
        }
      } finally {
        await sink.close();
      }
      _downloadedPath = file.path;
      await _launchInstaller(file.path);
    } on Object {
      state = state.copyWith(phase: UpdatePhase.error);
    } finally {
      client.close();
    }
  }

  Future<void> _launchInstaller(String path) async {
    try {
      final outcome = await _deviceChannel.invokeMethod<String>('installApk', {'path': path});
      if (outcome == 'permission') {
        state = state.copyWith(phase: UpdatePhase.permissionNeeded);
      } else {
        state = state.copyWith(phase: UpdatePhase.available, progress: 1);
      }
    } on Object {
      state = state.copyWith(phase: UpdatePhase.error);
    }
  }

  /// Hides the overview update banner for the rest of this session.
  void dismiss() => state = state.copyWith(dismissed: true);
}

/// Provides the in-app update state on direct builds.
final updateProvider = NotifierProvider<UpdateController, UpdateState>(UpdateController.new);
