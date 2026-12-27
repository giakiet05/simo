import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/days.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../core/schedule.dart';
import '../../ui/charts.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/theme.dart';
import '../debts/debts_page.dart';
import '../goals/goals_page.dart';
import '../recurring/recurring_pages.dart';
import '../settings/export_page.dart';
import '../transactions/filter.dart';
import '../transactions/transaction_rows.dart';
import '../transactions/transactions_page.dart';
import '../wallets/wallets_page.dart';
import 'links.dart';

/// Content of a card, the words that say it was saved, a small note, and a link to the matching screen.
typedef CardParts = ({Widget body, String? saved, String? note, ({String label, VoidCallback open})? link});

const _shortList = 5;
const _tile = 38.0;

double _num(Object? value) => value == null ? 0 : double.parse('$value');

/// Turns the cards the server sends into widgets.
class CardBodies {
  /// Creates the drawing for one card.
  const CardBodies(this._context, this._ref, {required this.l, required this.onAsk, required this.busy});

  final BuildContext _context;
  final WidgetRef _ref;

  /// Formats of the user.
  final L10n l;

  /// Sends a new question.
  final ValueChanged<String> onAsk;

  /// Whether an answer is arriving.
  final bool busy;

  /// Returns the content of a card. Unknown types show nothing; the answer text still does.
  CardParts? describe(ChatCard card) {
    final payload = card.payload;
    // The server sends an empty list as a bare array.
    final p = payload is Json ? payload : <String, dynamic>{'items': payload};
    return switch (card.type) {
      'overview' => _overview(Overview(p)),
      'transactions' => _transactions(p),
      'wallets' => _wallets(WalletList(p)),
      'wallet' => _wallet(WalletDetail(p)),
      'categories' => _categories(listOf(p['items'], Category.new)),
      'limits' => _limits(listOf(p['items'], (json) => json)),
      'debts' => _debts(DebtList(p)),
      'debt_person' => _debtPerson(DebtDetail(p)),
      'goals' => (body: _column([for (final goal in listOf(p['items'], Goal.new)) _goal(goal)]), saved: null, note: null, link: _screen('goals')),
      'recurring' => _recurring(RecurringList(p)),
      'quick_entries' => _quickEntries(listOf(p['items'], QuickEntry.new)),
      'transactions_saved' => _saved(_transactionList(p), switch (p['operation'] as String) {
        final operation when operation.endsWith('delete') => 'ai.deleted',
        final operation when operation.endsWith('update') => 'ai.edited',
        _ => 'ai.saved',
      }),
      'transaction_updated' => _saved(_updated(Transaction(p['before'] as Json), Transaction(p['after'] as Json)), 'ai.edited'),
      'wallet_saved' => _saved(_walletRow(Wallet(p)), 'ai.saved'),
      'adjusted' => _saved(_adjusted(p), 'ai.saved'),
      'transfer_saved' => _saved(_transfer(p), 'ai.moved'),
      'category_saved' => _saved(_categoryRow(Category(p)), 'ai.saved'),
      'changed' => _saved(_named(p, p['operation'] as String), (p['operation'] as String).endsWith('delete') ? 'ai.deleted' : 'ai.saved'),
      'debt_saved' => _saved(_debtSaved(DebtEntry(p['entry'] as Json), DebtPerson(p['person'] as Json)), 'ai.saved'),
      'goal_saved' => _saved(_goalSaved(p), 'ai.saved'),
      'recurring_saved' => _saved(_rule(RecurringRule(p)), 'ai.saved'),
      'memory_saved' => _saved(_memoryRow(Memory(p)), 'memory.saved'),
      'memory_deleted' => _saved(_memoryRow(Memory(p)), 'memory.deleted'),
      'undone' => _plain(Text(l.t('ai.undone'), style: Styles.section.copyWith(color: Palette.brand))),
      'stats' => _plain(_stats(p)),
      'comparison' => _plain(_comparison(p)),
      'month_forecast' => _plain(_monthForecast(p)),
      'balance_forecast' => _plain(_balanceForecast(p)),
      'anomalies' => _plain(_anomalies(p)),
      'repetitions' => _plain(_repetitions(listOf(p['items'], (json) => json))),
      'goal_plan' => (
        body: _column([for (final plan in listOf(p['items'], (json) => json)) _goalPlan(plan)]),
        saved: null,
        note: null,
        link: _screen('goals'),
      ),
      'scenario' => _plain(_scenario(p)),
      'purchase' => _plain(_purchase(p)),
      'limit_plan' => _plain(_limitPlan(p)),
      'calculation' => _plain(_big(p['expression'] as String, l.number(_num(p['result'])))),
      'screen' => _plain(_openButton(p)),
      'export' => _plain(_exportButton(p)),
      'choices' => _plain(_choices(listOf(p['options'], (json) => json))),
      'confirm' => _plain(_confirm(p['operation'] as String, p['preview'] as Json)),
      _ => null,
    };
  }

  CardParts _plain(Widget body) => (body: body, saved: null, note: null, link: null);
  CardParts _saved(Widget body, String key) => (body: body, saved: key, note: null, link: null);

  ({String label, VoidCallback open}) _screen(String screen) =>
      (label: l.t('ai.openScreen', {'name': l.t(screenNames[screen]!)}), open: () => openScreen(_context, _ref, screen));

  ({String label, VoidCallback open}) _view(Widget page) => (label: l.t('common.view'), open: () => openPage<void>(_context, page));

  Widget _column(List<Widget> children) => Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: children);

  Widget _memoryRow(Memory memory) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 8),
    child: Row(
      children: [
        Container(
          width: _tile,
          height: _tile,
          decoration: BoxDecoration(color: Palette.soft, borderRadius: BorderRadius.circular(13)),
          alignment: Alignment.center,
          child: const Line(LineIcon.bookmark, size: 20, color: Palette.brand),
        ),
        const SizedBox(width: 12),
        Expanded(child: Text(memory.content, style: Styles.body)),
      ],
    ),
  );

  Widget _big(String label, String value, {Widget? aside, Color? color, bool end = false}) {
    final figure = Column(
      crossAxisAlignment: end ? CrossAxisAlignment.end : CrossAxisAlignment.start,
      children: [
        Text(label, style: Styles.label),
        FittedBox(
          fit: BoxFit.scaleDown,
          child: Text(value, style: Styles.title.copyWith(fontSize: 21, color: color)),
        ),
      ],
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: end
          ? figure
          : Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(child: figure),
                if (aside != null) ...[const SizedBox(width: 12), aside],
              ],
            ),
    );
  }

  Widget _fact(String label, String value, {Color? color, Widget? child}) => Container(
    constraints: const BoxConstraints(minHeight: 40),
    decoration: const BoxDecoration(
      border: Border(top: BorderSide(color: Palette.line)),
    ),
    child: Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Flexible(child: Text(label, style: Styles.label)),
        const SizedBox(width: 12),
        Flexible(
          child:
              child ??
              Text(
                value,
                textAlign: TextAlign.right,
                style: Styles.section.copyWith(color: color),
              ),
        ),
      ],
    ),
  );

  Widget _hint(String text) => Padding(
    padding: const EdgeInsets.only(top: 6),
    child: Text(text, style: Styles.small),
  );

  Widget _transactionRow(Transaction item) => ListRow(
    leading: transactionTile(item, size: _tile),
    title: transactionTitle(item, l),
    detail: '${l.relative(item.occurredOn)}, ${item.isTransfer ? '${item.walletName} → ${item.toWalletName}' : item.walletName}',
    amount: transactionAmount(item, l),
    amountColor: kindColor(item.kind),
  );

  Widget _transactionList(Json p) {
    final count = p['count'] as int;
    return _column([
      for (final item in listOf(p['items'], Transaction.new).take(_shortList)) _transactionRow(item),
      if (count > _shortList) _hint(l.t('ai.txTotal', {'count': count, 'amount': l.money(p['total'] as String)})),
    ]);
  }

  CardParts _overview(Overview p) {
    final net = _num(p.income) - _num(p.expense);
    return (
      body: _column([
        _big(l.t('category.spentIn', {'month': l.monthInline(p.month)}), l.flow('expense', p.expense), color: kindColor('expense')),
        _fact(l.t('common.income'), l.flow('income', p.income), color: kindColor('income')),
        _fact(l.t('common.cashFlow'), l.money(net), color: net < 0 ? Palette.expense : null),
      ]),
      saved: null,
      note: null,
      link: _screen('overview'),
    );
  }

  CardParts _transactions(Json p) {
    final items = listOf(p['items'], Transaction.new);
    final summary = Totals(p['summary'] as Json);
    final filter = p['filter'] as Json;
    final expense = _num(summary.expense);
    final kind = expense > 0 || filter['kind'] == 'expense' ? 'expense' : 'income';
    String? first(String key) => (filter[key] as List?)?.firstOrNull as String?;
    return (
      body: _column([
        // Transfers alone add up to nothing, so only their count stands there.
        if (expense == 0 && _num(summary.income) == 0)
          Text(l.t('tx.count', {'count': summary.count}), style: Styles.title)
        else
          _big(l.t('tx.count', {'count': summary.count}), l.flow(kind, expense > 0 ? expense : summary.income), color: kindColor(kind)),
        for (final item in items.take(_shortList)) _transactionRow(item),
        if (items.isEmpty) _hint(l.t('tx.noneFound')),
      ]),
      saved: null,
      note: null,
      link: items.isEmpty
          ? null
          : _view(
              TransactionsPage(
                initial: TransactionFilter(
                  from: filter['from'] as String?,
                  to: filter['to'] as String?,
                  kind: filter['kind'] as String?,
                  walletId: first('wallet_ids'),
                  categoryId: filter['uncategorized'] == true ? TransactionFilter.uncategorized : first('category_ids'),
                  min: filter['min_amount'] as String?,
                  max: filter['max_amount'] as String?,
                  text: filter['text'] as String?,
                ),
              ),
            ),
    );
  }

  Widget _walletRow(Wallet wallet) => ListRow(
    leading: Tile(wallet.icon, color: wallet.color, size: _tile),
    title: wallet.name,
    amount: l.money(wallet.balance),
  );

  CardParts _wallets(WalletList p) => (
    body: _column([
      _big(l.t('wallet.total'), l.money(p.totalAssets)),
      TileGrid(
        columns: 2,
        children: [
          for (final wallet in p.items)
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(20)),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Tile(wallet.icon, color: wallet.color, size: 32),
                  const SizedBox(height: 7),
                  Text(wallet.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.small),
                  FittedBox(
                    fit: BoxFit.scaleDown,
                    child: Text(l.money(wallet.balance), style: Styles.section),
                  ),
                ],
              ),
            ),
        ],
      ),
    ]),
    saved: null,
    note: null,
    link: _screen('wallets'),
  );

  CardParts _wallet(WalletDetail p) => (
    body: _column([
      _walletRow(p),
      _fact(l.t('wallet.inflow', {'month': l.monthInline(p.month)}), l.flow('income', p.inflow), color: Palette.income),
      _fact(l.t('wallet.outflow', {'month': l.monthInline(p.month)}), l.flow('expense', p.outflow), color: Palette.expense),
    ]),
    saved: null,
    note: null,
    link: _view(WalletPage(p.id)),
  );

  CategoryBar _bar(Category item) => (
    id: item.id,
    name: item.name,
    icon: item.icon,
    color: item.color,
    total: _num(item.total),
    limit: item.limit == null ? null : _num(item.limit),
  );

  CardParts _categories(List<Category> items) => (
    body: CategoryBars([
      for (final item in items.where((item) => _num(item.total) > 0 || item.limit != null || items.length == 1).take(8)) _bar(item),
    ]),
    saved: null,
    note: null,
    link: _screen('categories'),
  );

  Widget _categoryRow(Category category) => category.limit == null
      ? ListRow(
          leading: Tile(category.icon, color: category.color, size: _tile),
          title: category.name,
        )
      : CategoryBars([_bar(category)]);

  /// Limits, the most used first.
  CardParts _limits(List<Json> all) {
    // The question is where money is tight, so categories far from their limit only fill in when nothing is close.
    final close = all.where((item) => item['state'] != 'ok');
    final items = (close.isEmpty ? all : close).take(_shortList).toList();
    return (
      body: items.isEmpty
          ? Text(l.t('category.noLimit'), style: Styles.body)
          : CategoryBars([
              for (final item in items)
                (
                  id: item['category_id'] as String,
                  name: item['name'] as String,
                  icon: item['icon'] as String,
                  color: item['color'] as String,
                  total: _num(item['spent']),
                  limit: _num(item['limit']),
                ),
            ]),
      saved: null,
      note: items.isEmpty ? null : l.t('ai.limitCount', {'count': items.length, 'all': all.length}),
      link: _screen('categories'),
    );
  }

  Widget _personRow(DebtPerson person) {
    final balance = _num(person.balance);
    return ListRow(
      leading: Initial(person.name, size: _tile),
      title: person.name,
      detail: l.t(balance > 0 ? 'debt.owesMe' : (balance < 0 ? 'debt.iOwe' : 'debt.settled')),
      amount: l.money(balance.abs()),
      amountColor: signColor(balance),
    );
  }

  CardParts _debts(DebtList p) => (
    body: _column([
      Row(
        children: [
          Expanded(child: _big(l.t('debt.owesMe'), l.brief(p.owedToMe), color: signColor(_num(p.owedToMe)))),
          const SizedBox(width: 12),
          Expanded(child: _big(l.t('debt.iOwe'), l.brief(p.owedByMe), color: signColor(-_num(p.owedByMe)))),
        ],
      ),
      for (final person in p.items.where((person) => _num(person.balance) != 0).take(6)) _personRow(person),
    ]),
    saved: null,
    note: null,
    link: _screen('debts'),
  );

  String _directionName(String direction) => l.t(direction == 'gave' ? 'debt.gave' : 'debt.received');

  CardParts _debtPerson(DebtDetail p) => (
    body: _column([
      _personRow(p),
      for (final entry in p.entries.take(_shortList))
        _fact(
          '${l.relative(entry.occurredOn)}, ${entry.note.isEmpty ? _directionName(entry.direction) : entry.note}',
          l.signed(entry.direction == 'gave' ? _num(entry.amount) : -_num(entry.amount)),
          color: signColor(entry.direction == 'gave' ? 1 : -1),
        ),
    ]),
    saved: null,
    note: null,
    link: _view(DebtPersonPage(p.id)),
  );

  Widget _debtSaved(DebtEntry entry, DebtPerson person) => _column([
    _personRow(person),
    _fact(_directionName(entry.direction), l.money(entry.amount)),
    if (entry.walletName case final wallet?) _fact(l.t('common.wallet'), wallet),
  ]);

  String _missing(String missing) => _num(missing) > 0 ? '${l.t('goal.missing')} ${l.money(missing)}' : l.t('goal.full');

  Widget _goalLine(double percent, String name, String detail, {double? previous, double? moved, double size = 58}) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 6),
    child: Row(
      children: [
        Ring(percent, previous: previous, size: size),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
              if (moved != null) Text(l.signed(moved), style: Styles.section.copyWith(color: signColor(moved))),
              Text(detail, style: Styles.small),
            ],
          ),
        ),
      ],
    ),
  );

  Widget _goal(Goal goal) => _goalLine(goalPercent(goal), goal.name, _missing(goal.missing));

  Widget _goalSaved(Json p) {
    final goal = Goal(p['goal'] as Json);
    final direction = p['direction'] as String? ?? '';
    final amount = _num(p['amount'] == '' ? null : p['amount']);
    return _goalLine(
      goalPercent(goal),
      goal.name,
      _missing(goal.missing),
      previous: direction == 'deposit' ? _num(p['previous_saved']) / max(1, _num(goal.targetAmount)) * 100 : null,
      moved: direction.isEmpty ? null : (direction == 'deposit' ? amount : -amount),
      size: 76,
    );
  }

  Widget _goalPlan(Json plan) => _column([
    _goalLine(
      _num(plan['saved']) / max(1, _num(plan['target_amount'])) * 100,
      plan['name'] as String,
      '${l.t('goal.missing')} ${l.money(plan['missing'] as String)}',
    ),
    if (plan['monthly_needed'] case final String needed) _fact(l.t('ai.needMonthly'), l.money(needed)),
    _fact(l.t('ai.actualMonthly'), l.money(plan['average_monthly_deposit'] as String)),
    _fact(
      l.t('ai.projected'),
      plan['projected_month'] == null ? l.t('ai.never') : l.month(plan['projected_month'] as String),
      color: plan['late'] == true ? Palette.warn : null,
    ),
  ]);

  Widget _ruleRow(RecurringRule rule, String detail) => ListRow(
    leading: Tile(rule.categoryIcon, color: rule.categoryColor, size: _tile),
    title: rule.name,
    detail: detail,
    amount: l.flow(rule.kind, rule.amount),
    amountColor: kindColor(rule.kind),
  );

  CardParts _recurring(RecurringList p) => (
    body: _column([
      _big(l.t('recurring.upcoming', {'days': p.days}), l.money(p.upcomingExpense)),
      for (final rule in p.items.where((rule) => rule.isActive).take(6)) _ruleRow(rule, l.t('recurring.nextOn', {'date': l.date(rule.nextRunOn)})),
    ]),
    saved: null,
    note: null,
    link: _screen('recurring'),
  );

  Widget _rule(RecurringRule rule) => _column([
    _ruleRow(rule, scheduleOf(rule).describe(l)),
    if (rule.isActive) _fact(l.t('recurring.next'), l.relative(rule.nextRunOn)) else _fact(l.t('recurring.repeat'), l.t('recurring.off')),
  ]);

  CardParts _quickEntries(List<QuickEntry> items) => (
    body: _column([
      for (final entry in items)
        ListRow(
          leading: Tile(entry.categoryIcon, color: entry.categoryColor, size: _tile),
          title: entry.name,
          detail: entry.walletName,
          amount: l.money(entry.amount),
        ),
    ]),
    saved: null,
    note: null,
    link: _screen('quick_entries'),
  );

  Widget _updated(Transaction before, Transaction after) {
    final none = l.t('common.none');
    final uncategorized = l.t('common.uncategorized');
    return _column([
      _transactionRow(after),
      for (final (key, old, now) in [
        ('common.amount', l.money(before.amount), l.money(after.amount)),
        ('common.category', before.categoryName ?? uncategorized, after.categoryName ?? uncategorized),
        ('common.wallet', before.walletName, after.walletName),
        ('common.date', l.relative(before.occurredOn), l.relative(after.occurredOn)),
        ('common.content', before.note, after.note),
      ])
        if (old != now)
          _fact(
            l.t(key),
            '',
            child: Text.rich(
              TextSpan(
                children: [
                  TextSpan(
                    text: old.isEmpty ? none : old,
                    style: Styles.label.copyWith(decoration: TextDecoration.lineThrough),
                  ),
                  TextSpan(text: '  ${now.isEmpty ? none : now}', style: Styles.section),
                ],
              ),
              textAlign: TextAlign.right,
            ),
          ),
    ]);
  }

  Widget _adjusted(Json p) {
    final wallet = Wallet(p['wallet'] as Json);
    final delta = p['delta'] as String;
    return _column([
      ListRow(
        leading: Tile(wallet.icon, color: wallet.color, size: _tile),
        title: wallet.name,
        detail: l.t('adjust.title'),
        amount: l.signed(delta),
        amountColor: signColor(_num(delta)),
      ),
      _fact(l.t('adjust.inApp'), l.money(p['before'] as String)),
      _fact(l.t('adjust.actual'), l.money(p['after'] as String)),
    ]);
  }

  Widget _transfer(Json p) {
    Widget side(Wallet wallet) => Expanded(
      child: Column(
        children: [
          Tile(wallet.icon, color: wallet.color, size: 42),
          const SizedBox(height: 6),
          Text(wallet.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.section.copyWith(fontSize: 13)),
          FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(l.money(wallet.balance), style: Styles.small),
          ),
        ],
      ),
    );
    return _column([
      Row(
        children: [
          side(Wallet(p['from'] as Json)),
          Column(
            children: [
              Text(l.money(p['amount'] as String), style: Styles.strong),
              const Line(LineIcon.arrowRight, size: 26, color: Palette.brand),
            ],
          ),
          side(Wallet(p['to'] as Json)),
        ],
      ),
    ]);
  }

  Widget _named(Json p, String operation) {
    final name = p['name'] as String;
    final detail = p['detail'] as String? ?? '';
    final amount = p['amount'] as String?;
    final key = 'op.$operation';
    return ListRow(
      leading: operation.startsWith('debt_person')
          ? Initial(name, size: _tile)
          : Tile(p['icon'] as String? ?? 'tag', color: p['color'] as String?, size: _tile),
      title: name,
      detail: detail.isNotEmpty ? detail : (l.has(key) ? l.t(key) : null),
      amount: amount == null || amount.isEmpty ? null : l.money(amount),
    );
  }

  Widget _confirm(String operation, Json preview) {
    final key = 'op.$operation';
    final set = preview['set'] as Json? ?? const {};
    return _column([
      Text(l.has(key) ? l.t(key) : l.t('ai.agree'), style: Styles.section),
      if (preview.containsKey('items')) ...[
        _transactionList(preview),
        // The new values of a bulk change.
        if (set['wallet'] case final String wallet when wallet.isNotEmpty) _fact(l.t('common.wallet'), wallet),
        if (set['category'] case final String category when category.isNotEmpty) _fact(l.t('common.category'), category),
        if (set['occurred_on'] case final String day when day.isNotEmpty) _fact(l.t('common.date'), l.relative(day)),
        if (set['amount'] case final String amount when amount.isNotEmpty) _fact(l.t('common.amount'), l.money(amount)),
      ] else if (preview.containsKey('delta'))
        _adjusted(preview)
      else
        _named(preview, operation),
    ]);
  }

  /// Names a period: a month when it is one, otherwise its days.
  String _period(String from, String to) =>
      monthRange(monthOf(from)).from == from && monthOf(from) == monthOf(to) ? l.month(monthOf(from)) : '${l.date(from)} – ${l.date(to)}';

  Widget _barRow(String name, Widget bar, String value) => SizedBox(
    height: 32,
    child: Row(
      children: [
        SizedBox(
          width: 78,
          child: Text(name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.label),
        ),
        const SizedBox(width: 10),
        Expanded(child: bar),
        const SizedBox(width: 10),
        SizedBox(
          width: 62,
          child: Text(value, textAlign: TextAlign.right, maxLines: 1, style: Styles.section.copyWith(fontSize: 13)),
        ),
      ],
    ),
  );

  Widget _stats(Json p) {
    final by = p['group_by'] as String? ?? '';
    final result = p['result'] as Json;
    final summary = result['summary'] as Json;
    final groups = listOf(result['groups'], (json) => json);
    final largest = groups.fold(1.0, (most, group) => max(most, _num(group['total'])));
    final key = 'ai.group.$by';
    String name(String key) => switch (by) {
      'month' => l.month(key),
      'day' => l.date(key),
      'week' => '${l.date(key)} – ${l.date(addDays(key, 6))}',
      'weekday' => l.weekdayName(int.parse(key[0])),
      _ => key,
    };
    return _column([
      _big(
        '${l.t(result['kind'] == 'income' ? 'common.income' : 'common.expense')}, ${l.t('tx.count', {'count': summary['count'] as int})}',
        l.flow(result['kind'] as String, summary['total'] as String),
        color: kindColor(result['kind'] as String),
        aside: Text(_period(result['from'] as String, result['to'] as String), style: Styles.small),
      ),
      if (groups.isEmpty)
        _fact(l.t('ai.average'), l.money(summary['average'] as String))
      else ...[
        Text(l.has(key) ? l.t(key) : l.t('ai.stats'), style: Styles.section),
        for (final group in groups.take(12))
          _barRow(
            name(group['key'] as String),
            ProgressBar(
              _num(group['total']) / largest,
              track: Colors.transparent,
              color: _num(group['total']) == largest ? Palette.brand : const Color(0xFF8FBAB5),
            ),
            l.brief(group['total'] as String),
          ),
      ],
    ]);
  }

  Widget _comparison(Json p) {
    final before = _period(p['previous_from'] as String, p['previous_to'] as String);
    final now = _period(p['from'] as String, p['to'] as String);
    final items = listOf(p['by_category'], (json) => json).take(_shortList).toList();
    final largest = items.fold(1.0, (most, item) => max(most, _num(item['change']).abs()));
    Widget box(String label, Object? figures, {bool current = false}) => Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(color: current ? Palette.soft : Palette.card, borderRadius: BorderRadius.circular(16)),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: Styles.small.copyWith(color: current ? Palette.brand : null)),
          FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(l.money((figures! as Json)['total'] as String), style: Styles.section),
          ),
        ],
      ),
    );
    return _column([
      Text(l.t('ai.compareWith', {'period': before}), style: Styles.section),
      Text(l.t('ai.sameDays', {'days': daysBetween(p['from'] as String, p['to'] as String) + 1}), style: Styles.small),
      const SizedBox(height: 10),
      ButtonRow(children: [box(before, p['previous']), box(now, p['current'], current: true)]),
      const SizedBox(height: 8),
      for (final item in items) _changeRow(item['name'] as String, _num(item['change']), largest),
    ]);
  }

  /// A change around a middle line: more to the right, less to the left.
  Widget _changeRow(String name, double change, double largest) {
    Widget half({required bool shown, required bool right}) => Expanded(
      child: Align(
        alignment: right ? Alignment.centerLeft : Alignment.centerRight,
        child: FractionallySizedBox(
          widthFactor: shown ? change.abs() / largest : 0,
          child: Container(
            height: 10,
            decoration: BoxDecoration(color: right ? Palette.over : Palette.brand, borderRadius: BorderRadius.circular(4)),
          ),
        ),
      ),
    );
    return _barRow(
      name,
      Row(
        children: [
          half(shown: change < 0, right: false),
          Container(width: 1, color: Palette.track),
          half(shown: change > 0, right: true),
        ],
      ),
      '${change > 0 ? '+' : (change < 0 ? '−' : '')}${l.brief(change.abs())}',
    );
  }

  Widget _monthForecast(Json p) {
    final previous = l.monthName(p['previous_month'] as String);
    return _column([
      Row(
        children: [
          Expanded(child: _big(l.t('ai.forecastEnd'), l.brief(p['forecast'] as String))),
          const SizedBox(width: 12),
          _big(previous, l.brief(p['previous_spent'] as String), end: true),
        ],
      ),
      ForecastChart(
        daily: [for (final value in p['daily'] as List) _num(value)],
        days: (p['days_elapsed'] as int) + (p['days_left'] as int),
        forecast: _num(p['forecast']),
        previous: _num(p['previous_spent']),
        previousName: previous,
      ),
      if (p['low_confidence'] == true) _hint(l.t('ai.lowConfidence')),
    ]);
  }

  Widget _balanceForecast(Json p) {
    final lowest = p['lowest_balance'] as String;
    return _column([
      _big(l.t('ai.balanceOn', {'date': l.date(p['until'] as String)}), l.money(p['forecast'] as String)),
      _fact(l.t('common.today'), l.money(p['balance'] as String)),
      _fact(l.t('ai.lowest', {'date': l.date(p['lowest_on'] as String)}), l.money(lowest), color: _num(lowest) < 0 ? Palette.expense : null),
      if (p['low_confidence'] == true) _hint(l.t('ai.lowConfidence')),
    ]);
  }

  Widget _flagged(String label, {required String title, required String detail, required String amount, bool warn = true}) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const SizedBox(height: 4),
      Pill(label, warn: warn),
      ListRow(
        leading: const Tile('tag', size: _tile),
        title: title,
        detail: detail,
        amount: amount,
      ),
    ],
  );

  Widget _anomalies(Json p) {
    final large = listOf(p['unusually_large'], (json) => json).take(3);
    final twice = [for (final group in p['possible_duplicates'] as List? ?? const []) listOf(group, (json) => json)]
        .where((group) => group.isNotEmpty)
        .take(3);
    final surges = listOf(p['category_surges'], (json) => json).take(3);
    String title(Json item) => (item['note'] as String).isEmpty ? item['category'] as String : item['note'] as String;
    return _column([
      for (final group in twice)
        _flagged(
          l.t('ai.duplicate'),
          title: title(group.first),
          detail: '${l.relative(group.first['occurred_on'] as String)}, ${l.t('ai.timesText', {'count': group.length})}',
          amount: l.money(group.first['amount'] as String),
        ),
      for (final item in large)
        _flagged(
          l.t('ai.large'),
          title: title(item),
          detail: '${l.relative(item['occurred_on'] as String)}, ${l.t('ai.largeText', {'amount': l.money(_num(item['typical']))})}',
          amount: l.money(item['amount'] as String),
        ),
      for (final item in surges)
        _flagged(
          l.t('ai.surge'),
          title: item['category'] as String,
          detail: l.t('ai.surgeText', {'amount': l.money(item['average'] as String)}),
          amount: l.money(item['current'] as String),
        ),
      if (large.isEmpty && twice.isEmpty && surges.isEmpty) Text(l.t('ai.nothingOdd'), style: Styles.body),
    ]);
  }

  Widget _repetitions(List<Json> items) => _column([
    if (items.isEmpty) Text(l.t('ai.noRepeats'), style: Styles.body),
    for (final item in items.take(4)) ...[
      _flagged(
        Schedule(frequency: item['frequency'] as String, monthDay: int.parse((item['last_on'] as String).substring(8))).describe(l),
        title: item['name'] as String,
        detail: l.t('ai.repeatsText', {'count': item['count'] as int, 'date': l.date(item['last_on'] as String)}),
        amount: l.money(item['amount'] as String),
        warn: false,
      ),
      MainButton(
        l.t('ai.setRecurring'),
        kind: ButtonKind.soft,
        height: 46,
        onPressed: busy ? null : () => onAsk('${l.t('ai.setRecurring')}: ${item['name']} ${l.money(item['amount'] as String)}'),
      ),
      const SizedBox(height: 8),
    ],
  ]);

  /// What a purchase would change, with the numbers before and after it.
  Widget _scenario(Json p) {
    final result = p['result'] as Json;
    final (before, after) = (result['before'] as Json, result['after'] as Json);
    String plus(Object? value) => '${_num(value) > 0 ? '+' : ''}${l.brief(_num(value))}';
    double assets(Json side) => _num((side['balance'] as Json)['forecast']);
    final flow = _num(after['cash_flow']);
    return _column([
      for (final change in listOf(p['changes'], (json) => json).where((change) => change['type'] == 'purchase'))
        ListRow(
          leading: const Tile('bag', color: '#D22F74', size: _tile),
          title: switch (change['name']) {
            final String name when name.isNotEmpty => name,
            _ => l.t(change['kind'] == 'income' ? 'common.income' : 'common.expense'),
          },
          detail: switch (change['on']) {
            final String day when day.isNotEmpty => l.date(day),
            _ => null,
          },
          amount: l.money(_num(change['amount'])),
        ),
      for (final (label, old, now, color) in [
        if (result['cash_flow_month'] case final String month)
          (l.t('ai.cashFlowIn', {'month': l.monthInline(month)}), plus(before['cash_flow']), plus(after['cash_flow']), signColor(flow)),
        (l.t('wallet.total'), l.brief(assets(before)), l.brief(assets(after)), assets(after) < 0 ? Palette.expense : null),
      ])
        _fact(
          label,
          '',
          child: FittedBox(
            fit: BoxFit.scaleDown,
            child: Row(
              children: [
                Text(old, style: Styles.label),
                const Padding(
                  padding: EdgeInsets.symmetric(horizontal: 4),
                  child: Line(LineIcon.chevronRight, size: 14, color: Palette.muted),
                ),
                Text(now, style: Styles.section.copyWith(color: color)),
              ],
            ),
          ),
        ),
      const Divider(height: 1, color: Palette.line),
      _hint(l.t('ai.simulated')),
    ]);
  }

  Widget _link(String label, LineIcon icon, VoidCallback onTap) => Align(
    alignment: Alignment.centerLeft,
    child: TextButton.icon(
      onPressed: onTap,
      style: TextButton.styleFrom(
        backgroundColor: Palette.soft,
        minimumSize: const Size(48, 48),
        padding: const EdgeInsets.symmetric(horizontal: 18),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
      ),
      icon: Line(icon, size: 18, color: Palette.brand),
      label: Text(label),
    ),
  );

  Widget _openButton(Json p) {
    final screen = p['screen'] as String;
    return _link(
      l.t('ai.openScreen', {'name': l.t(screenNames[screen] ?? 'nav.overview')}),
      LineIcon.arrowRight,
      () => openScreen(_context, _ref, screen, id: p['id'] as String?, month: p['month'] as String?),
    );
  }

  Widget _exportButton(Json p) {
    final format = p['format'] as String;
    return _link(
      l.t('ai.download', {'format': formatName(format)}),
      LineIcon.download,
      () => exportFile(_ref, format: format, from: p['from'] as String?, to: p['to'] as String?),
    );
  }

  Widget _choices(List<Json> options) => Wrap(
    spacing: 8,
    runSpacing: 8,
    children: [
      for (final option in options)
        Material(
          color: Palette.soft,
          borderRadius: BorderRadius.circular(18),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: busy ? null : () => onAsk(option['label'] as String),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 48),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 9),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(option['label'] as String, style: Styles.section.copyWith(color: Palette.brand)),
                    if (option['detail'] case final String detail when detail.isNotEmpty) Text(detail, style: Styles.small),
                  ],
                ),
              ),
            ),
          ),
        ),
    ],
  );

  String _shortDay(String day) {
    final parts = day.split('-');
    return '${int.parse(parts[2])}/${int.parse(parts[1])}';
  }

  Widget _purchase(Json p) {
    final name = p['name'] as String;
    final amount = '${p['amount']}';
    final keep = '${p['keep']}';
    final income = p['income'] as Json?;
    final day = p['day'] as Json;
    final wait = p['wait'] as Json?;
    final lowConfidence = p['low_confidence'] == true;
    final verdict = day['verdict'] as String;
    final isNo = verdict == 'goals' || verdict == 'short';
    final twoCols = verdict != 'ok' && wait != null;
    final delays = listOf(day['delays'], (json) => json);
    final hasGoals = _num(day['reserved_for_goals']) > 0 || (wait != null && _num(wait['reserved_for_goals']) > 0) || delays.isNotEmpty;

    final (badgeBg, badgeFg, badgeKey) = switch (verdict) {
      'goals' || 'short' => (const Color(0xFFFBE3E4), const Color(0xFFB4232B), 'advice.no'),
      'tight' => (const Color(0xFFFFF3CF), const Color(0xFF6E4D00), 'advice.tight'),
      _ => (const Color(0xFFDDEFE5), const Color(0xFF14693B), 'advice.ok'),
    };

    final dayOn = day['on'] as String;
    final dayColLabel = dayOn == l.today ? l.t('advice.today') : l.t('advice.onDay', {'date': _shortDay(dayOn)});
    final basis = income == null
        ? l.t('advice.basisKeep', {'keep': l.brief(keep)})
        : (income['day'] != null
              ? l.t('advice.basis', {'income': l.brief('${income['amount']}'), 'day': '${income['day']}', 'keep': l.brief(keep)})
              : l.t('advice.basisIncome', {'income': l.brief('${income['amount']}'), 'keep': l.brief(keep)}));

    Widget dataRow(String label, String left, {Color? leftColor, String? right, bool border = true}) => Container(
      constraints: const BoxConstraints(minHeight: 42),
      padding: const EdgeInsets.symmetric(vertical: 8),
      decoration: border
          ? const BoxDecoration(
              border: Border(top: BorderSide(color: Palette.line)),
            )
          : null,
      child: Row(
        children: [
          Expanded(
            child: Text(label, style: Styles.body.copyWith(fontSize: 13.5, fontWeight: FontWeight.w400)),
          ),
          const SizedBox(width: 8),
          Text(
            left,
            softWrap: false,
            textAlign: TextAlign.right,
            style: Styles.strong.copyWith(fontSize: 13.5, color: leftColor ?? Palette.ink),
          ),
          if (twoCols) ...[
            const SizedBox(width: 14),
            ConstrainedBox(
              constraints: const BoxConstraints(minWidth: 68),
              child: Text(
                right ?? '',
                softWrap: false,
                textAlign: TextAlign.right,
                style: Styles.strong.copyWith(fontSize: 13.5, color: Palette.ink),
              ),
            ),
          ],
        ],
      ),
    );

    return _column([
      Padding(
        padding: const EdgeInsets.only(bottom: 12),
        child: Row(
          children: [
            const Tile('bag', color: '#D22F74', size: 40),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
                  const SizedBox(height: 1),
                  Text(l.money(amount), style: Styles.strong),
                ],
              ),
            ),
            const SizedBox(width: 8),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
              decoration: BoxDecoration(color: badgeBg, borderRadius: BorderRadius.circular(10)),
              child: Text(
                l.t(badgeKey),
                softWrap: false,
                style: Styles.small.copyWith(color: badgeFg, fontWeight: FontWeight.w600),
              ),
            ),
          ],
        ),
      ),
      if (twoCols)
        Container(
          constraints: const BoxConstraints(minHeight: 32),
          padding: const EdgeInsets.only(top: 6, bottom: 2),
          decoration: const BoxDecoration(
            border: Border(top: BorderSide(color: Palette.line)),
          ),
          child: Row(
            children: [
              const Spacer(),
              Text(dayColLabel, softWrap: false, style: Styles.small),
              const SizedBox(width: 14),
              ConstrainedBox(
                constraints: const BoxConstraints(minWidth: 68),
                child: Text(
                  l.t('advice.wait', {'date': _shortDay(wait['on'] as String)}),
                  softWrap: false,
                  textAlign: TextAlign.right,
                  style: Styles.small.copyWith(color: Palette.brand, fontWeight: FontWeight.w600),
                ),
              ),
            ],
          ),
        ),
      dataRow(
        twoCols ? l.t('advice.lowest') : l.t('advice.lowestOn', {'date': _shortDay(day['lowest_on'] as String)}),
        l.brief('${day['lowest_balance']}'),
        leftColor: _num(day['lowest_balance']) < 0 ? Palette.expense : Palette.ink,
        right: wait == null ? null : l.brief('${wait['lowest_balance']}'),
        border: !twoCols,
      ),
      if (hasGoals && isNo) ...[
        dataRow(
          l.t('advice.fromGoals'),
          l.brief('${day['from_goals']}'),
          leftColor: _num(day['from_goals']) > 0 ? Palette.expense : Palette.ink,
          right: wait == null ? null : (_num(wait['from_goals']) == 0 ? '0' : l.brief('${wait['from_goals']}')),
        ),
        for (final delay in delays)
          dataRow(
            delay['name'] as String,
            delay['months'] != null
                ? l.t('advice.late', {'count': delay['months'] as int})
                : l.t('advice.missing', {'amount': l.brief('${delay['amount']}')}),
            leftColor: Palette.expense,
            right: l.t('advice.same'),
          ),
      ],
      if (hasGoals && !isNo) ...[
        dataRow(
          l.t('advice.reserved'),
          l.brief('${day['reserved_for_goals']}'),
          right: wait == null ? null : l.brief('${wait['reserved_for_goals']}'),
        ),
        dataRow(l.t('advice.free'), l.brief('${day['free']}'), right: wait == null ? null : l.brief('${wait['free']}')),
      ],
      if (isNo)
        Padding(
          padding: const EdgeInsets.only(top: 4, bottom: 10),
          child: MainButton(
            l.t('advice.saveFor', {'name': name}),
            kind: ButtonKind.soft,
            height: 48,
            onPressed: () =>
                openPage<void>(_context, GoalForm(initialName: name, initialTargetAmount: amount, initialTargetDate: wait?['on'] as String?)),
          ),
        ),
      Container(
        padding: const EdgeInsets.only(top: 8, bottom: 4),
        decoration: const BoxDecoration(
          border: Border(top: BorderSide(color: Palette.line)),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(basis, style: Styles.small),
            if (lowConfidence) ...[const SizedBox(height: 4), Text(l.t('ai.lowConfidence'), style: Styles.small)],
          ],
        ),
      ),
    ]);
  }

  Widget _limitPlan(Json p) {
    final items = listOf(p['items'], (json) => json);
    final freed = '${p['freed']}';
    final showFreed = p['save'] != null || _num(freed) > 0;
    return _column([
      Padding(
        padding: const EdgeInsets.only(bottom: 4),
        child: Row(
          children: [
            Expanded(child: Text(l.t('common.category'), style: Styles.small)),
            const SizedBox(width: 8),
            Text(l.t('advice.limitEach'), softWrap: false, style: Styles.small),
          ],
        ),
      ),
      for (final item in items)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Row(
            children: [
              Tile(item['icon'] as String? ?? 'tag', color: item['color'] as String?, size: _tile),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(item['name'] as String, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
                    Text(l.t('advice.usual', {'amount': l.money('${item['usual']}')}), style: Styles.small),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(l.money('${item['limit']}'), softWrap: false, style: Styles.strong),
                  if (_num(item['cut']) > 0) Text(l.t('advice.cut', {'amount': l.brief('${item['cut']}')}), softWrap: false, style: Styles.small),
                ],
              ),
            ],
          ),
        ),
      if (showFreed)
        Container(
          margin: const EdgeInsets.only(top: 6),
          padding: const EdgeInsets.only(top: 10, bottom: 4),
          decoration: const BoxDecoration(
            border: Border(top: BorderSide(color: Palette.line)),
          ),
          child: Row(
            children: [
              Expanded(child: Text(l.t('advice.freed'), style: Styles.label)),
              const SizedBox(width: 8),
              Text(l.money(freed), softWrap: false, style: Styles.title),
            ],
          ),
        ),
    ]);
  }
}
