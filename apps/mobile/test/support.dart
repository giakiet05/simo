import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:simo_mobile/app.dart';
import 'package:simo_mobile/core/data.dart';
import 'package:simo_mobile/core/l10n.dart';
import 'package:simo_mobile/core/models.dart';
import 'package:simo_mobile/core/session.dart';
import 'package:simo_mobile/ui/glyph.dart';

/// Keeps the token in memory.
class MemoryTokens implements TokenStore {
  /// The saved token.
  String? token;

  @override
  Future<String?> read() async => token;

  @override
  Future<void> write(String? token) async => this.token = token;
}

/// A server that answers from a table and records what it was asked.
class FakeServer {
  /// Creates a server with an account that has one wallet and one category.
  FakeServer() {
    on('GET /me', {
      'id': 'u1',
      'email': 'demo@example.test',
      'display_name': 'Demo',
      'avatar_url': null,
      'language': 'vi',
      'currency': 'VND',
      'timezone': 'Asia/Ho_Chi_Minh',
      'utc_offset_minutes': 420,
      'muted_notices': <String>[],
      'onboarding': {'has_wallet': true, 'has_transaction': true},
    });
    on('GET /notices', {'items': <Object>[], 'unread': 0});
    on('GET /wallets', {
      'items': [wallet],
      'total_assets': '500000',
    });
    on('GET /categories', {
      'items': [category],
    });
    on('GET /overview', {
      'month': '2026-12',
      'income': '0',
      'expense': '250000',
      'categories': <Object>[],
      'expense_by_month': <Object>[],
      'recent_transactions': <Object>[],
      'wallets': [wallet],
      'total_assets': '500000',
      'quick_entries': <Object>[],
    });
    on('GET /transactions', {
      'items': <Object>[],
      'months': <Object>[],
      'years': <Object>[],
      'summary': {'count': 0, 'income': '0', 'expense': '0'},
    });
  }

  /// The only wallet.
  static const wallet = {
    'id': 'w1',
    'name': 'Tiền mặt',
    'icon': 'money',
    'color': '#0E8294',
    'initial_balance': '0',
    'balance': '500000',
    'is_default': true,
    'exclude_from_total': false,
  };

  /// Creates an expense or income in the only wallet and category.
  static Json transaction(String id, String note, String amount, String day, {String kind = 'expense'}) => {
    'id': id,
    'kind': kind,
    'amount': amount,
    'formula': null,
    'note': note,
    'wallet_id': 'w1',
    'wallet_name': 'Tiền mặt',
    'wallet_icon': 'money',
    'wallet_color': '#0E8294',
    'category_id': 'c1',
    'category_name': 'Ăn uống',
    'category_icon': 'food',
    'category_color': '#DF5015',
    'occurred_on': day,
    'created_at': '${day}T05:00:00Z',
  };

  /// The only category.
  static const category = {
    'id': 'c1',
    'kind': 'expense',
    'name': 'Ăn uống',
    'icon': 'food',
    'color': '#DF5015',
    'total': '0',
    'count': 0,
    'limit': null,
    'left': null,
  };

  /// A second wallet, for transfers.
  static const bank = {
    'id': 'w2',
    'name': 'VietinBank',
    'icon': 'bank',
    'color': '#1F62AE',
    'initial_balance': '0',
    'balance': '3000000',
    'is_default': false,
    'exclude_from_total': false,
  };

  /// A transfer from the bank to the first wallet, as the list of transactions has it.
  static Json transfer(String id, String note, String amount, String day) => {
    'id': id,
    'kind': 'transfer',
    'amount': amount,
    'formula': null,
    'note': note,
    'wallet_id': 'w2',
    'wallet_name': 'VietinBank',
    'wallet_icon': 'bank',
    'wallet_color': '#1F62AE',
    'to_wallet_id': 'w1',
    'to_wallet_name': 'Tiền mặt',
    'to_wallet_icon': 'money',
    'to_wallet_color': '#0E8294',
    'category_id': null,
    'category_name': null,
    'category_icon': null,
    'category_color': null,
    'occurred_on': day,
    'created_at': '${day}T05:00:00Z',
  };

  final _answers = <String, http.Response Function()>{};

  /// Every request as "METHOD /path" with its body.
  final requests = <({String call, Json? body})>[];

  /// Address of every request, with its query.
  final addresses = <Uri>[];

  /// Simulates a lost connection.
  bool offline = false;

  /// Answers a call with data.
  void on(String call, Object? data, {String? undoId}) => _answers[call] = () => _json(200, {
    'success': true,
    'data': data,
    'meta': {'request_id': 'r', 'undo_id': ?undoId},
  });

  /// Answers a call with an error.
  void fail(String call, int status, String code) => _answers[call] = () => _json(status, {
    'success': false,
    'error': {'code': code, 'message': 'x', 'details': <Object>[], 'request_id': 'r'},
  });

  /// Answers a call with server-sent events.
  void stream(String call, List<(String, Json)> events) =>
      _answers[call] = () =>
          http.Response.bytes(utf8.encode([for (final (name, data) in events) 'event: $name\ndata: ${jsonEncode(data)}\n\n'].join()), 200);

  static http.Response _json(int status, Json body) => http.Response.bytes(utf8.encode(jsonEncode(body)), status);

  /// Bodies sent to a call.
  List<Json?> sent(String call) => [
    for (final request in requests)
      if (request.call == call) request.body,
  ];

  /// The HTTP client of the app.
  late final http.Client client = MockClient((request) async {
    if (offline) throw http.ClientException('no network');
    final call = '${request.method} ${request.url.path.replaceFirst('/api/v1', '')}';
    addresses.add(request.url);
    requests.add((call: call, body: request.body.isEmpty ? null : jsonDecode(request.body) as Json));
    // An open stream that never says anything stands for the live updates.
    final answer = _answers[call];
    return answer == null
        ? _json(404, {
            'error': {'code': 'NOT_FOUND'},
          })
        : answer();
  });
}

/// Starts the whole app against [server].
Future<ProviderContainer> startApp(WidgetTester tester, FakeServer server, {String? token = 'token', MemoryTokens? tokens}) async {
  tester.view.physicalSize = const Size(780, 1688);
  tester.view.devicePixelRatio = 2;
  addTearDown(tester.view.reset);
  SharedPreferences.setMockInitialValues({});
  late Dictionaries words;
  late SharedPreferences prefs;
  await tester.runAsync(() async {
    await IconSet.load();
    words = await Dictionaries.load();
    prefs = await SharedPreferences.getInstance();
  });
  tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(const MethodChannel('simo/device'), (_) async => 'Asia/Ho_Chi_Minh');
  await tester.pumpWidget(
    ProviderScope(
      retry: (_, _) => null,
      overrides: [
        dictionariesProvider.overrideWithValue(words),
        prefsProvider.overrideWithValue(prefs),
        tokenStoreProvider.overrideWithValue(tokens ?? MemoryTokens()),
        savedTokenProvider.overrideWithValue(token),
        httpProvider.overrideWithValue(server.client),
        // The connection for live updates reconnects forever, which a test cannot wait for.
        liveUpdatesProvider.overrideWithValue(null),
      ],
      child: const SimoApp(),
    ),
  );
  await tester.pumpAndSettle();
  return ProviderScope.containerOf(tester.element(find.byType(Navigator).first));
}

/// Loads the formats of a user at noon on 25 December 2026 in Vietnam.
Future<L10n> formats({String language = 'vi', String currency = 'VND'}) async =>
    L10n(await Dictionaries.load(), language: language, currency: currency, utcOffset: const Duration(hours: 7), now: DateTime.utc(2026, 12, 25, 5));
