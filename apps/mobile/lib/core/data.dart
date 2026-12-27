import 'dart:async';
import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import 'api.dart';
import 'config.dart';
import 'days.dart';
import 'l10n.dart';
import 'models.dart';
import 'session.dart';

/// Whether the server cannot be reached right now.
class Offline extends Notifier<bool> {
  @override
  bool build() => false;

  /// Records the outcome of a request.
  void report({required bool reached}) => state = !reached;
}

/// Provides the connection state.
final offlineProvider = NotifierProvider<Offline, bool>(Offline.new);

/// The HTTP client. Tests replace it.
final httpProvider = Provider<http.Client>((ref) {
  final client = http.Client();
  ref.onDispose(client.close);
  return client;
});

/// Provides the API of the server.
final apiProvider = Provider(
  (ref) => Api(
    client: ref.watch(httpProvider),
    baseUrl: Config.apiUrl,
    token: () => ref.read(sessionProvider),
    onReached: ref.read(offlineProvider.notifier).report,
    onExpired: () => unawaited(ref.read(sessionProvider.notifier).end(expired: true)),
  ),
);

/// Counts changes. Everything on screen reloads when it goes up.
class Revision extends Notifier<int> {
  @override
  int build() => 0;

  /// Reloads what is on screen.
  void bump() => state++;
}

/// Provides the change counter.
final revisionProvider = NotifierProvider<Revision, int>(Revision.new);

/// One resource by its path: first the copy on the phone, then the server's answer.
final resourceProvider = StreamProvider.autoDispose.family<dynamic, String>((ref, path) async* {
  ref.watch(revisionProvider);
  final cache = ref.watch(cacheProvider);
  final api = ref.watch(apiProvider);
  final saved = cache.read(path);
  if (saved != null) yield jsonDecode(saved);
  try {
    final data = (await api.get(path)).data;
    await cache.write(path, jsonEncode(data));
    yield data;
  } on OfflineError {
    if (saved == null) rethrow;
  }
});

/// A list that grows page by page.
typedef PageList = ({List<Json> pages, String? next});

/// Loads the pages of a list path.
class Pages extends AsyncNotifier<PageList> {
  /// Creates the list of [path].
  Pages(this.path);

  /// Path without a cursor.
  final String path;

  int _wanted = 1;

  @override
  Future<PageList> build() async {
    ref.watch(revisionProvider);
    final cache = ref.watch(cacheProvider);
    final api = ref.watch(apiProvider);
    final saved = cache.read(path);
    if (saved != null && !state.hasValue) state = AsyncData((pages: [jsonDecode(saved) as Json], next: null));
    try {
      // After a change the pages already open load again, so the list keeps its place.
      PageList list = (pages: [], next: null);
      do {
        list = await _append(api, list);
      } while (list.pages.length < _wanted && list.next != null);
      await cache.write(path, jsonEncode(list.pages.first));
      return list;
    } on OfflineError {
      if (saved == null) rethrow;
      return (pages: [jsonDecode(saved) as Json], next: null);
    }
  }

  Future<PageList> _append(Api api, PageList list) async {
    final reply = await api.get(withQuery(path, {'cursor': list.next}));
    return (pages: [...list.pages, reply.data as Json], next: reply.nextCursor);
  }

  /// Loads the next page. Failing leaves the list as it is.
  Future<void> more() async {
    final list = state.value;
    if (list?.next == null) return;
    try {
      state = AsyncData(await _append(ref.read(apiProvider), list!));
      _wanted = list.pages.length + 1;
    } on Exception {
      // The offline banner already tells why.
    }
  }
}

/// Provides lists by path.
final pagesProvider = AsyncNotifierProvider.autoDispose.family<Pages, PageList, String>(Pages.new);

/// Every loaded page of a list as one list.
extension PageItems on PageList {
  /// Joins the `items` of all pages.
  List<T> items<T>(T Function(Json) create) => [for (final page in pages) ...listOf(page['items'], create)];
}

/// Typed access to the resources the screens use.
extension Resources on WidgetRef {
  AsyncValue<T> _one<T>(String path, T Function(Json) create) => watch(resourceProvider(path)).whenData((json) => create(json as Json));

  /// The signed-in user.
  AsyncValue<Profile> get profile => _one('/me', Profile.new);

  /// The first screen of a month.
  AsyncValue<Overview> overview(String month) => _one('/overview?month=$month', Overview.new);

  /// Every wallet.
  AsyncValue<WalletList> get wallets => _one('/wallets', WalletList.new);

  /// One wallet and its flow in a month.
  AsyncValue<WalletDetail> wallet(String id, String month) => _one('/wallets/$id?month=$month', WalletDetail.new);

  /// Categories with the totals of a month.
  AsyncValue<List<Category>> categories(String month) => _one('/categories?month=$month', (json) => listOf(json['items'], Category.new));

  /// Every goal.
  AsyncValue<List<Goal>> get goals => _one('/goals', (json) => listOf(json['items'], Goal.new));

  /// One goal and its history.
  AsyncValue<GoalDetail> goal(String id) => _one('/goals/$id', GoalDetail.new);

  /// Every recurring rule.
  AsyncValue<RecurringList> get recurring => _one('/recurring-rules', RecurringList.new);

  /// Detected regular expenses and active recurring expenses with annual totals.
  AsyncValue<RegularPayments> get regularPayments => _one('/regular-payments', RegularPayments.new);

  /// Proactive notices for the signed-in user.
  AsyncValue<NoticeList> get notices => _one('/notices', NoticeList.new);

  /// The debt book.
  AsyncValue<DebtList> get debts => _one('/debt-people', DebtList.new);

  /// One person of the debt book.
  AsyncValue<DebtDetail> debtPerson(String id) => _one('/debt-people/$id', DebtDetail.new);

  /// Every quick entry.
  AsyncValue<List<QuickEntry>> get quickEntries => _one('/quick-entries', (json) => listOf(json['items'], QuickEntry.new));

  /// Lasting facts remembered by the assistant.
  AsyncValue<MemoryList> get memories => _one('/ai/memories', MemoryList.new);

  /// Income and expenses of every month, oldest first.
  AsyncValue<List<MonthFlow>> get cashFlow => _one('/stats/cash-flow', (json) => listOf(json['months'], MonthFlow.new));

  /// Totals by category of a month.
  AsyncValue<List<CategoryTotal>> categoryStats(String month, String kind) =>
      _one('/stats/categories?month=$month&kind=$kind', (json) => listOf(json['items'], CategoryTotal.new));

  /// A list that loads page by page.
  AsyncValue<PageList> pages(String path) => watch(pagesProvider(path));
}

/// Every wallet, for pickers. Empty until loaded.
final walletsNowProvider = Provider.autoDispose<List<Wallet>>((ref) {
  final json = ref.watch(resourceProvider('/wallets')).value;
  return json == null ? const [] : WalletList(json as Json).items;
});

/// Categories of one kind with the totals of this month, for pickers. Empty until loaded.
final categoriesNowProvider = Provider.autoDispose.family<List<Category>, String>((ref, kind) {
  final month = monthOf(ref.watch(l10nProvider).today);
  final json = ref.watch(resourceProvider('/categories?month=$month')).value as Json?;
  return [...listOf(json?['items'], Category.new).where((category) => category.kind == kind)];
});

/// Returns the wallet used when none is chosen.
Wallet? defaultWallet(List<Wallet> wallets) => wallets.where((wallet) => wallet.isDefault).firstOrNull ?? wallets.firstOrNull;

/// Texts of every language. Set in main.
final dictionariesProvider = Provider<Dictionaries>((ref) => throw UnimplementedError('Set in main'));

/// The present, refreshed when the app comes back and every minute, so "today" never goes stale.
class Clock extends Notifier<DateTime> {
  @override
  DateTime build() {
    final timer = Timer.periodic(const Duration(minutes: 1), (_) => refresh());
    final lifecycle = AppLifecycleListener(onResume: refresh);
    ref
      ..onDispose(timer.cancel)
      ..onDispose(lifecycle.dispose);
    return DateTime.now();
  }

  /// Reads the clock again.
  void refresh() => state = DateTime.now();
}

/// Provides the present.
final clockProvider = NotifierProvider<Clock, DateTime>(Clock.new);

/// Settings of the user that change how things are written.
final _writingProvider = Provider((ref) {
  final signedIn = ref.watch(sessionProvider) != null;
  final json = signedIn ? ref.watch(resourceProvider('/me')).value as Json? : null;
  final phone = WidgetsBinding.instance.platformDispatcher.locale.languageCode;
  final offset = json?['utc_offset_minutes'] as int? ?? DateTime.now().timeZoneOffset.inMinutes;
  return (language: json?['language'] as String? ?? (phone == 'vi' ? 'vi' : 'en'), currency: json?['currency'] as String? ?? 'VND', offset: offset);
});

/// Provides the texts and formats of the user.
final l10nProvider = Provider((ref) {
  final (:language, :currency, :offset) = ref.watch(_writingProvider);
  final utcOffset = Duration(minutes: offset);
  // Selecting the day keeps the screens from rebuilding every minute.
  ref.watch(clockProvider.select((now) => toDay(now.toUtc().add(utcOffset))));
  return L10n(ref.watch(dictionariesProvider), language: language, currency: currency, utcOffset: utcOffset, now: ref.read(clockProvider));
});

/// Listens for changes made on other devices while the app is open.
final liveUpdatesProvider = Provider.autoDispose<void>((ref) {
  StreamSubscription<void>? subscription;
  Timer? retry;
  var delay = 2;
  late final void Function() connect;
  void reload() => ref.read(revisionProvider.notifier).bump();

  void later() {
    retry?.cancel();
    retry = Timer(Duration(seconds: delay), () {
      connect();
      // Changes during a lost connection were never announced.
      reload();
    });
    delay = (delay * 2).clamp(2, 60);
  }

  void close() {
    retry?.cancel();
    unawaited(subscription?.cancel());
    subscription = null;
  }

  connect = () {
    close();
    subscription = ref
        .read(apiProvider)
        .events('GET', '/events')
        .listen(
          (event) {
            delay = 2;
            if (event.name == 'changed') reload();
          },
          onError: (_) => later(),
          onDone: later,
        );
  };

  final lifecycle = AppLifecycleListener(
    onPause: close,
    onResume: () {
      delay = 2;
      reload();
      connect();
    },
  );
  connect();
  ref
    ..onDispose(close)
    ..onDispose(lifecycle.dispose);
});
