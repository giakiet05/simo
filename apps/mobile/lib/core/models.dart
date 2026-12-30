/// Typed views over the JSON of the API. They cost nothing at run time and name the
/// same fields as `docs/api.md`. Amounts stay decimal text and are only parsed for display.
library;

/// A JSON object.
typedef Json = Map<String, dynamic>;

/// Reads a list of objects.
List<T> listOf<T>(dynamic json, T Function(Json) create) => [for (final item in json as List? ?? const []) create(item as Json)];

/// The signed-in user.
extension type Profile(Json json) {
  String get id => json['id'] as String;
  String get email => json['email'] as String;
  String get displayName => json['display_name'] as String;
  String? get avatarUrl => json['avatar_url'] as String?;
  int get utcOffsetMinutes => json['utc_offset_minutes'] as int;
  String get timezone => json['timezone'] as String;
  String get language => json['language'] as String;
  String get currency => json['currency'] as String;
  List<String> get mutedNotices => [for (final item in json['muted_notices'] as List? ?? const []) item as String];
  Onboarding get onboarding => Onboarding(json['onboarding'] as Json);

  /// Whether this server lets the user delete everything, which only development servers do.
  bool get canWipe => json['can_wipe'] as bool? ?? false;
}

/// Which first steps are done.
extension type Onboarding(Json json) {
  bool get hasWallet => json['has_wallet'] as bool;
  bool get hasTransaction => json['has_transaction'] as bool;
}

/// A place that holds money.
extension type Wallet(Json json) {
  String get id => json['id'] as String;
  String get name => json['name'] as String;
  String get icon => json['icon'] as String;
  String get color => json['color'] as String;
  String get initialBalance => json['initial_balance'] as String;
  String get balance => json['balance'] as String;
  bool get isDefault => json['is_default'] as bool;
  bool get excludeFromTotal => json['exclude_from_total'] as bool;
}

/// Every wallet and the total.
extension type WalletList(Json json) {
  List<Wallet> get items => listOf(json['items'], Wallet.new);
  String get totalAssets => json['total_assets'] as String;
}

/// A wallet and its money flow in one month.
extension type WalletDetail(Json json) implements Wallet {
  String get month => json['month'] as String;
  String get inflow => json['inflow'] as String;
  String get outflow => json['outflow'] as String;
}

/// One line of wallet history.
extension type Movement(Json json) {
  String get source => json['source'] as String;
  String get sourceId => json['source_id'] as String;
  String get occurredOn => json['occurred_on'] as String;
  String get note => json['note'] as String;
  String get delta => json['delta'] as String;
  String? get title => json['title'] as String?;
  String? get categoryIcon => json['category_icon'] as String?;
  String? get categoryColor => json['category_color'] as String?;
}

/// Money moved between two wallets.
extension type Transfer(Json json) {
  String get id => json['id'] as String;
  String get fromWalletId => json['from_wallet_id'] as String;
  String get fromWalletName => json['from_wallet_name'] as String;
  String get toWalletId => json['to_wallet_id'] as String;
  String get toWalletName => json['to_wallet_name'] as String;
  String get amount => json['amount'] as String;
  String get note => json['note'] as String;
  String get occurredOn => json['occurred_on'] as String;
  String get createdAt => json['created_at'] as String;
}

/// A correction of a wallet balance.
extension type Adjustment(Json json) {
  String get id => json['id'] as String;
  String get walletName => json['wallet_name'] as String;
  String get delta => json['delta'] as String;
  String get note => json['note'] as String;
  String get occurredOn => json['occurred_on'] as String;
}

/// A category with its total in one month.
extension type Category(Json json) {
  String get id => json['id'] as String;
  String get kind => json['kind'] as String;
  String get name => json['name'] as String;
  String get icon => json['icon'] as String;
  String get color => json['color'] as String;
  String get total => json['total'] as String;
  int get count => json['count'] as int;
  String? get limit => json['limit'] as String?;
  String? get left => json['left'] as String?;
}

/// Stands for the hidden category of entries without one, in the app and in API filters.
const uncategorizedId = 'none';

/// Spending or income of one category; id is null for uncategorized.
extension type CategoryTotal(Json json) {
  String? get categoryId => json['category_id'] as String?;
  String? get name => json['name'] as String?;
  String? get icon => json['icon'] as String?;
  String? get color => json['color'] as String?;
  String get total => json['total'] as String;
  int get count => json['count'] as int;
  num get share => json['share'] as num;
  String? get limit => json['limit'] as String?;
  String? get left => json['left'] as String?;
}

/// One expense, income or transfer. A transfer leaves the wallet and enters the to-wallet.
extension type Transaction(Json json) {
  String get id => json['id'] as String;
  String get kind => json['kind'] as String;
  String get amount => json['amount'] as String;
  String? get formula => json['formula'] as String?;
  String get note => json['note'] as String;
  String get walletId => json['wallet_id'] as String;
  String get walletName => json['wallet_name'] as String;
  String? get walletIcon => json['wallet_icon'] as String?;
  String? get walletColor => json['wallet_color'] as String?;
  String? get toWalletName => json['to_wallet_name'] as String?;
  String? get toWalletIcon => json['to_wallet_icon'] as String?;
  String? get toWalletColor => json['to_wallet_color'] as String?;
  String? get categoryId => json['category_id'] as String?;
  String? get categoryName => json['category_name'] as String?;
  String? get categoryIcon => json['category_icon'] as String?;
  String? get categoryColor => json['category_color'] as String?;
  String get occurredOn => json['occurred_on'] as String;
  String? get effectiveMonth => json['effective_month'] as String?;
  String get createdAt => json['created_at'] as String;
  bool get isTransfer => kind == 'transfer';
  bool get isRefund => kind == 'refund';

  /// The same record in the shape of the transfer endpoints.
  Transfer get transfer => Transfer({...json, 'from_wallet_id': walletId, 'from_wallet_name': walletName});
}

/// Income and expenses of a list, a month or a year of transactions.
extension type Totals(Json json) {
  int get count => json['count'] as int;
  String get income => json['income'] as String;
  String get expense => json['expense'] as String;
}

/// A saved expense that is recorded with one tap.
extension type QuickEntry(Json json) {
  String get id => json['id'] as String;
  String get name => json['name'] as String;
  String get amount => json['amount'] as String;
  String? get categoryId => json['category_id'] as String?;
  String? get categoryIcon => json['category_icon'] as String?;
  String? get categoryColor => json['category_color'] as String?;
  String? get walletId => json['wallet_id'] as String?;
  String? get walletName => json['wallet_name'] as String?;
  int? get pinPosition => json['pin_position'] as int?;
}

/// Income and expenses of one month.
extension type MonthFlow(Json json) {
  String get month => json['month'] as String;
  String get income => json['income'] as String;
  String get expense => json['expense'] as String;
  String get net => json['net'] as String;
}

/// Everything the first screen shows.
extension type Overview(Json json) {
  String get month => json['month'] as String;
  String get income => json['income'] as String;
  String get expense => json['expense'] as String;
  List<CategoryTotal> get categories => listOf(json['categories'], CategoryTotal.new);
  List<MonthFlow> get expenseByMonth => listOf(json['expense_by_month'], MonthFlow.new);
  List<Transaction> get recentTransactions => listOf(json['recent_transactions'], Transaction.new);
  List<Wallet> get wallets => listOf(json['wallets'], Wallet.new);
  String get totalAssets => json['total_assets'] as String;
  List<QuickEntry> get quickEntries => listOf(json['quick_entries'], QuickEntry.new);
}

/// Something the user saves for.
extension type Goal(Json json) {
  String get id => json['id'] as String;
  String get name => json['name'] as String;
  String get icon => json['icon'] as String;
  String get color => json['color'] as String;
  String get targetAmount => json['target_amount'] as String;
  String? get targetDate => json['target_date'] as String?;
  String get note => json['note'] as String;
  String get saved => json['saved'] as String;
  String? get completedOn => json['completed_on'] as String?;
  String get missing => json['missing'] as String;
  String? get monthlyNeeded => json['monthly_needed'] as String?;
}

/// Money put into or taken out of a goal.
extension type GoalEntry(Json json) {
  String get id => json['id'] as String;
  String get direction => json['direction'] as String;
  String get amount => json['amount'] as String;
  String get note => json['note'] as String;
  String get occurredOn => json['occurred_on'] as String;
}

/// A goal with its history.
extension type GoalDetail(Json json) implements Goal {
  List<GoalEntry> get entries => listOf(json['entries'], GoalEntry.new);
}

/// A payment the server records by itself.
extension type RecurringRule(Json json) {
  String get id => json['id'] as String;
  String get kind => json['kind'] as String;
  String get name => json['name'] as String;
  String get amount => json['amount'] as String;
  String? get categoryId => json['category_id'] as String?;
  String? get categoryName => json['category_name'] as String?;
  String? get categoryIcon => json['category_icon'] as String?;
  String? get categoryColor => json['category_color'] as String?;
  String? get walletId => json['wallet_id'] as String?;
  String? get walletName => json['wallet_name'] as String?;
  String get frequency => json['frequency'] as String;
  int get every => json['every'] as int;
  List<int>? get weekdays => (json['weekdays'] as List?)?.cast<int>();
  int? get monthDay => json['month_day'] as int?;
  String get nextRunOn => json['next_run_on'] as String;
  String get runTime => (json['run_time'] as String?) ?? '00:00';
  bool get isActive => json['is_active'] as bool;
}

/// Every recurring rule and what is due soon.
extension type RecurringList(Json json) {
  List<RecurringRule> get items => listOf(json['items'], RecurringRule.new);
  int get days => json['days'] as int;
  String get upcomingExpense => json['upcoming_expense'] as String;
  String get upcomingIncome => json['upcoming_income'] as String;
}

/// A repeated payment detected from manual expenses that has no rule yet.
extension type RegularPayment(Json json) {
  String get key => json['key'] as String;
  String get name => json['name'] as String;
  String get kind => json['kind'] as String;
  String get amount => json['amount'] as String;
  String? get previousAmount => json['previous_amount'] as String?;
  String get frequency => json['frequency'] as String;
  int get count => json['count'] as int;
  String get lastOn => json['last_on'] as String;
  String get nextOn => json['next_on'] as String;
  String get yearly => json['yearly'] as String;
  String? get categoryId => json['category_id'] as String?;
  String? get categoryIcon => json['category_icon'] as String?;
  String? get categoryColor => json['category_color'] as String?;
  String get walletId => json['wallet_id'] as String;
}

/// An active recurring expense rule paired with its annual cost.
extension type TrackedRule(Json json) {
  RecurringRule get rule => RecurringRule(json['rule'] as Json);
  String get yearly => json['yearly'] as String;
}

/// Regular payments summary: total per year, newly found expenses and active rules.
extension type RegularPayments(Json json) {
  String get yearly => json['yearly'] as String;
  List<RegularPayment> get found => listOf(json['found'], RegularPayment.new);
  List<TrackedRule> get tracked => listOf(json['tracked'], TrackedRule.new);
}

/// A person in the debt book. A positive balance is owed to the user.
extension type DebtPerson(Json json) {
  String get id => json['id'] as String;
  String get name => json['name'] as String;
  String get balance => json['balance'] as String;
}

/// Money that went to or came from a person.
extension type DebtEntry(Json json) {
  String get id => json['id'] as String;
  String get personId => json['person_id'] as String;
  String get direction => json['direction'] as String;
  String get amount => json['amount'] as String;
  String? get walletId => json['wallet_id'] as String?;
  String? get walletName => json['wallet_name'] as String?;
  String get note => json['note'] as String;
  String get occurredOn => json['occurred_on'] as String;
}

/// The whole debt book.
extension type DebtList(Json json) {
  String get owedToMe => json['owed_to_me'] as String;
  String get owedByMe => json['owed_by_me'] as String;
  List<DebtPerson> get items => listOf(json['items'], DebtPerson.new);
}

/// A person with the history.
extension type DebtDetail(Json json) implements DebtPerson {
  List<DebtEntry> get entries => listOf(json['entries'], DebtEntry.new);
}

/// A card inside an answer. The payload depends on the type.
extension type ChatCard(Json json) {
  String get type => json['type'] as String;
  dynamic get payload => json['payload'];
  String? get actionId => json['action_id'] as String?;
  String? get undoId => json['undo_id'] as String?;
  String? get status => json['status'] as String?;
}

/// One message of the conversation.
extension type ChatMessage(Json json) {
  String get id => json['id'] as String;
  String get role => json['role'] as String;
  String? get replyTo => json['reply_to'] as String?;
  String get content => json['content'] as String;
  bool get hasImage => json['has_image'] as bool? ?? false;
  List<ChatCard> get cards => listOf(json['cards'], ChatCard.new);
  String get status => json['status'] as String;
  String get createdAt => json['created_at'] as String;
}

/// One lasting fact or preference the user asked the assistant to keep.
extension type Memory(Json json) {
  String get id => json['id'] as String;
  String get content => json['content'] as String;
  String get createdAt => json['created_at'] as String;
  String get updatedAt => json['updated_at'] as String;
}

/// Every memory of the account with its limit.
extension type MemoryList(Json json) {
  List<Memory> get items => listOf(json['items'], Memory.new);
  int get limit => (json['limit'] as num).toInt();
}

/// One proactive notice from the server.
extension type Notice(Json json) {
  String get id => json['id'] as String;
  String get kind => json['kind'] as String;
  Json get data => json['data'] as Json? ?? const {};
  String get createdAt => json['created_at'] as String;
  bool get read => json['read'] as bool? ?? false;
}

/// List of proactive notices with the total unread count.
extension type NoticeList(Json json) {
  List<Notice> get items => listOf(json['items'], Notice.new);
  int get unread => json['unread'] as int? ?? 0;
}
