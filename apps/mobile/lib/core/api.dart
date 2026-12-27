import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:http/http.dart' as http;

import 'models.dart';
import 'sse.dart';

/// A request the server refused. The interface translates [code], never a message.
class ApiError implements Exception {
  /// Creates an error from a failed response.
  const ApiError(this.status, this.code, [this.details = const []]);

  /// HTTP status.
  final int status;

  /// Error code of `docs/api.md`.
  final String code;

  /// Fields that were wrong.
  final List<({String field, String code})> details;

  @override
  String toString() => 'ApiError($status $code)';
}

/// A request that never got an answer from the server.
class OfflineError implements Exception {
  /// Creates the error.
  const OfflineError();
}

/// A successful answer.
class Reply {
  /// Creates an answer from its parts.
  const Reply(this.data, {this.undoId, this.nextCursor});

  /// The content, a JSON value.
  final dynamic data;

  /// Present when the change can be undone.
  final String? undoId;

  /// Present when the list has more pages.
  final String? nextCursor;
}

/// Sends requests to the Simo server.
class Api {
  /// Creates a client. [token] returns the session, [onReached] learns whether the server
  /// answered and [onExpired] is called when the session is no longer valid.
  Api({required this._client, required String baseUrl, required this.token, required this.onReached, required this.onExpired})
    : _base = '$baseUrl/api/v1';

  static const _timeout = Duration(seconds: 20);

  final http.Client _client;
  final String _base;

  /// Returns the current session token.
  final String? Function() token;

  /// Reports whether the last request reached the server.
  final void Function({required bool reached}) onReached;

  /// Reports an expired session.
  final void Function() onExpired;

  /// Reads a resource.
  Future<Reply> get(String path) => _request('GET', path);

  /// Creates something or runs an action.
  Future<Reply> post(String path, [Json body = const {}]) => _request('POST', path, body);

  /// Changes some fields.
  Future<Reply> patch(String path, Json body) => _request('PATCH', path, body);

  /// Replaces a value.
  Future<Reply> put(String path, Json body) => _request('PUT', path, body);

  /// Deletes something.
  Future<Reply> delete(String path) => _request('DELETE', path);

  /// Downloads a file.
  Future<Uint8List> download(String path) async {
    final response = await _send('GET', path);
    return _guard(response.stream.toBytes());
  }

  /// Opens a stream of server-sent events. Cancelling the subscription closes the connection.
  Stream<ServerEvent> events(String method, String path, [Json? body, Duration? timeout]) async* {
    final response = await _send(method, path, body, timeout);
    try {
      yield* readEvents(response.stream.transform(utf8.decoder));
    } on http.ClientException {
      onReached(reached: false);
      throw const OfflineError();
    }
  }

  Future<Reply> _request(String method, String path, [Json? body]) async {
    final response = await _send(method, path, body);
    final json = jsonDecode(await _guard(response.stream.bytesToString())) as Json;
    final meta = json['meta'] as Json?;
    return Reply(json['data'], undoId: meta?['undo_id'] as String?, nextCursor: meta?['next_cursor'] as String?);
  }

  Future<http.StreamedResponse> _send(String method, String path, [Json? body, Duration? timeout]) async {
    final request = http.Request(method, Uri.parse(_base + path));
    final session = token();
    if (session != null) request.headers['Authorization'] = 'Bearer $session';
    if (body != null) {
      request.headers['Content-Type'] = 'application/json';
      request.body = jsonEncode(body);
    }
    final response = await _guard(_client.send(request), timeout);
    if (response.statusCode < 400) {
      onReached(reached: true);
      return response;
    }
    final text = await _guard(response.stream.bytesToString());
    final Json failure;
    try {
      failure = (jsonDecode(text) as Json)['error'] as Json;
    } on Object {
      // Only a proxy in front of a stopped server answers without the usual JSON.
      onReached(reached: false);
      throw const OfflineError();
    }
    onReached(reached: true);
    if (response.statusCode == 401 && session != null) onExpired();
    throw ApiError(response.statusCode, failure['code'] as String, [
      for (final detail in listOf(failure['details'], (json) => json)) (field: detail['field'] as String, code: detail['code'] as String),
    ]);
  }

  /// Turns every kind of connection failure into an [OfflineError].
  Future<T> _guard<T>(Future<T> work, [Duration? timeout]) async {
    try {
      return await work.timeout(timeout ?? _timeout);
    } on Exception {
      onReached(reached: false);
      throw const OfflineError();
    }
  }
}

/// Adds a query to a path, skipping empty values.
String withQuery(String path, Map<String, String?> values) {
  final parts = [
    for (final MapEntry(:key, :value) in values.entries)
      if (value != null && value.isNotEmpty) '$key=${Uri.encodeQueryComponent(value)}',
  ];
  return parts.isEmpty ? path : '$path${path.contains('?') ? '&' : '?'}${parts.join('&')}';
}
