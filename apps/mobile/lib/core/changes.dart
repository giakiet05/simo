import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../ui/toast.dart';
import 'api.dart';
import 'data.dart';
import 'l10n.dart';

/// Translates a failure into words for the user.
String errorText(Object error, L10n l) {
  if (error is OfflineError) return l.t('net.notSaved');
  if (error is ApiError) {
    final detail = error.details.firstOrNull;
    final names = [
      if (detail != null) ...['err.${detail.field}.${detail.code}', 'err.${detail.code}'],
      'err.${error.code}',
    ];
    final known = names.where(l.has).firstOrNull;
    if (known != null) return l.t(known);
  }
  return l.t('err.generic');
}

/// Runs changes: reloads the screens, confirms with a toast that offers undo, and explains
/// failures without losing what the user typed.
class Changes {
  /// Creates the runner.
  const Changes(this._ref);

  final Ref _ref;

  Toasts get _toasts => _ref.read(toastProvider.notifier);
  L10n get _l => _ref.read(l10nProvider);

  /// Runs [request] and returns its answer, or null when it failed.
  ///
  /// [done] gives the words of the confirmation. Errors accepted by [except] are thrown to
  /// the caller instead of being shown.
  Future<Reply?> run(Future<Reply> Function(Api api) request, {String Function(dynamic data)? done, bool Function(ApiError error)? except}) async {
    try {
      final reply = await request(_ref.read(apiProvider));
      _ref.read(revisionProvider.notifier).bump();
      if (done != null) {
        final undoId = reply.undoId;
        _toasts.show(Toast(done(reply.data), action: undoId == null ? null : (label: _l.t('common.undo'), run: () => undo(undoId))));
      }
      return reply;
    } on ApiError catch (error) {
      if (except?.call(error) ?? false) rethrow;
      _toasts.error(errorText(error, _l));
    } on OfflineError catch (error) {
      _toasts.error(errorText(error, _l));
    }
    return null;
  }

  /// Loads one record to show it. Returns null when that failed, after explaining why.
  Future<dynamic> load(String path) async {
    try {
      return (await _ref.read(apiProvider).get(path)).data;
    } on ApiError catch (error) {
      _toasts.error(errorText(error, _l));
    } on OfflineError {
      _toasts.error(_l.t('net.loadFailed'));
    }
    return null;
  }

  /// Takes a change back. Returns whether it worked.
  Future<bool> undo(String undoId) async => await run((api) => api.post('/undo/$undoId'), done: (_) => _l.t('ai.undone')) != null;
}

/// Provides the runner of changes.
final changesProvider = Provider(Changes.new);
