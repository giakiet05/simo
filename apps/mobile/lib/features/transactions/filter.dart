import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api.dart';
import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/formula.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/form.dart';
import '../../ui/glyph.dart';
import '../../ui/keypad.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/theme.dart';
import 'transaction_form.dart';

/// Which transactions a list shows.
class TransactionFilter {
  /// Creates a filter. Without [month] or days it covers all time.
  const TransactionFilter({this.month, this.from, this.to, this.kind, this.walletId, this.categoryId, this.min, this.max, this.text});

  /// A whole month.
  final String? month;

  /// First and last day, when it is not a month.
  final String? from;

  /// Last day.
  final String? to;

  /// 'expense', 'income' or 'transfer'.
  final String? kind;

  /// Only this wallet.
  final String? walletId;

  /// Only this category; [uncategorized] for those without one.
  final String? categoryId;

  /// Smallest amount.
  final String? min;

  /// Largest amount.
  final String? max;

  /// Words to look for.
  final String? text;

  /// The category id of transactions without a category.
  static const uncategorized = uncategorizedId;

  /// Path of the list in the API.
  String get path => withQuery('/transactions', {
    'month': month,
    'from': from,
    'to': to,
    'kind': kind,
    'wallet_id': walletId,
    'category_id': categoryId,
    'min_amount': min,
    'max_amount': max,
    'q': text,
  });

  /// How many limits are set besides the words.
  int get count => [month ?? from ?? to, kind, walletId, categoryId, min ?? max].nonNulls.length;

  /// Whether anything narrows the list.
  bool get isActive => count > 0 || text != null;

  /// First and last day, or null for all time.
  DayRange? get range => month != null ? monthRange(month!) : (from == null || to == null ? null : (from: from!, to: to!));

  /// The same limits without some of them.
  TransactionFilter without({bool time = false, bool kind = false, bool wallet = false, bool category = false, bool amount = false}) =>
      TransactionFilter(
        month: time ? null : month,
        from: time ? null : from,
        to: time ? null : to,
        kind: kind ? null : this.kind,
        walletId: wallet ? null : walletId,
        categoryId: category ? null : categoryId,
        min: amount ? null : min,
        max: amount ? null : max,
        text: text,
      );

  /// The same limits with other words to look for.
  TransactionFilter withText(String? text) =>
      TransactionFilter(month: month, from: from, to: to, kind: kind, walletId: walletId, categoryId: categoryId, min: min, max: max, text: text);
}

/// Names the period of a filter.
Period periodOf(TransactionFilter filter, String today) {
  final range = filter.range;
  if (range == null) return filter.from == null && filter.to == null ? Period.allTime : Period.custom;
  return Period.values.firstWhere((period) => period.range(today) == range, orElse: () => filter.month == null ? Period.custom : Period.pickMonth);
}

/// The limits of a filter as chips on the header. Tapping one removes it.
class FilterChips extends ConsumerWidget {
  /// Creates the chips.
  const FilterChips(this.filter, {required this.onChanged, super.key});

  /// The limits.
  final TransactionFilter filter;

  /// Called with the filter that is left.
  final ValueChanged<TransactionFilter> onChanged;

  String _time(L10n l) => switch (periodOf(filter, l.today)) {
    Period.pickMonth => l.month(filter.month!),
    Period.custom => [
      for (final day in [filter.from, filter.to]) day == null ? '' : l.date(day),
    ].join(' – ').trim(),
    final period => l.t(period.key),
  };

  String _amount(L10n l) => switch ((filter.min, filter.max)) {
    (final min?, final max?) => '${l.brief(min)} – ${l.brief(max)}',
    (final min?, _) => '${l.t('common.from')} ${l.brief(min)}',
    (_, final max) => '${l.t('common.to')} ${l.brief(max!)}',
  };

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == filter.walletId).firstOrNull;
    final category = [
      for (final kind in const ['expense', 'income']) ...ref.watch(categoriesNowProvider(kind)),
    ].where((category) => category.id == filter.categoryId).firstOrNull;
    final chips = [
      if (filter.month != null || filter.from != null || filter.to != null) (_time(l), filter.without(time: true)),
      if (filter.kind != null) (l.t('common.${filter.kind}'), filter.without(kind: true)),
      if (filter.walletId != null) (wallet?.name ?? l.t('common.wallet'), filter.without(wallet: true)),
      if (filter.categoryId != null)
        (
          filter.categoryId == TransactionFilter.uncategorized ? l.t('common.uncategorized') : category?.name ?? l.t('common.category'),
          filter.without(category: true),
        ),
      if (filter.min != null || filter.max != null) (_amount(l), filter.without(amount: true)),
    ];
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (final (label, rest) in chips)
          Semantics(
            button: true,
            label: l.t('tx.removeFilter', {'name': label}),
            excludeSemantics: true,
            child: Material(
              color: Palette.deep,
              borderRadius: BorderRadius.circular(16),
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: () => onChanged(rest),
                child: Container(
                  height: 44,
                  padding: const EdgeInsets.only(left: 14, right: 11),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Flexible(
                        child: Text(
                          label,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Styles.body.copyWith(color: Colors.white),
                        ),
                      ),
                      const SizedBox(width: 7),
                      const Line(LineIcon.x, size: 15, color: Colors.white),
                    ],
                  ),
                ),
              ),
            ),
          ),
      ],
    );
  }
}

/// Sets every limit of a list.
class FilterPage extends ConsumerStatefulWidget {
  /// Creates the screen for the current [filter].
  const FilterPage(this.filter, {super.key});

  /// The current limits.
  final TransactionFilter filter;

  @override
  ConsumerState<FilterPage> createState() => _FilterPageState();
}

class _FilterPageState extends FormState<FilterPage> {
  TransactionFilter get _start => widget.filter;

  late Period _period;
  late String _month;
  late String _from;
  late String _to;
  late String? _kind = _start.kind;
  late String? _walletId = _start.walletId;
  late String? _categoryId = _start.categoryId;
  late AmountInput _min;
  late AmountInput _max;
  bool _allCategories = false;

  @override
  void prepare() {
    _period = periodOf(_start, l.today);
    _month = _start.month ?? monthOf(l.today);
    final month = monthRange(monthOf(l.today));
    _from = _start.range?.from ?? _start.from ?? month.from;
    _to = _start.range?.to ?? _start.to ?? month.to;
    _min = AmountInput.saved(_start.min, l.separators);
    _max = AmountInput.saved(_start.max, l.separators);
  }

  @override
  String get snapshot => '';

  void _apply() {
    if (_period == Period.custom && !check(_from.compareTo(_to) > 0 ? 'err.dateOrder' : null)) return;
    final range = switch (_period) {
      Period.custom => (from: _from, to: _to),
      Period.pickMonth => monthRange(_month),
      _ => _period.range(l.today),
    };
    final month = range != null && range == monthRange(monthOf(range.from)) ? monthOf(range.from) : null;
    close(
      TransactionFilter(
        month: month,
        from: month == null ? range?.from : null,
        to: month == null ? range?.to : null,
        kind: _kind,
        walletId: _walletId,
        categoryId: _categoryId,
        min: _min.isPositive ? _min.amount : null,
        max: _max.isPositive ? _max.amount : null,
        text: _start.text,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final kinds = switch (_kind) {
      null => ['expense', 'income'],
      'transfer' => const <String>[],
      'refund' => ['expense'],
      final kind => [kind],
    };
    final categories = [for (final kind in kinds) ...ref.watch(categoriesNowProvider(kind))];
    final chosen = categories.where((category) => category.id == _categoryId);
    final shown = _allCategories || categories.length <= 8 ? categories : {...chosen, ...categories.take(7)}.take(7).toList();
    Widget title(String text) => Padding(
      padding: const EdgeInsets.only(top: 18, bottom: 10),
      child: Text(text, style: Styles.section),
    );
    Widget amount(String label, AmountInput input, ValueChanged<AmountInput> onChanged) => ChoiceChipBox(
      selected: false,
      height: 52,
      onTap: () => editAmount(context, title: label, input: input, optional: true, onChanged: (value) => setState(() => onChanged(value))),
      child: Text(input.isPositive ? l.money(input.value!) : label, style: input.isPositive ? Styles.strong : Styles.label),
    );
    Widget day(String label, String value, ValueChanged<String> onChanged) => ChoiceChipBox(
      selected: false,
      height: 52,
      onTap: () async {
        final picked = await pickDay(context, value: value);
        if (picked != null) setState(() => onChanged(picked));
      },
      child: Text('$label ${l.date(value)}'),
    );
    return SheetPage(
      title: l.t('tx.filter'),
      leave: Leave.close,
      actions: [
        TextButton(
          onPressed: () => close(TransactionFilter(text: _start.text)),
          style: TextButton.styleFrom(foregroundColor: Colors.white, minimumSize: const Size(44, 44)),
          child: Text(l.t('tx.filterReset')),
        ),
      ],
      bottom: MainButton(l.t('tx.filterApply'), onPressed: _apply),
      children: [
        Padding(
          padding: const EdgeInsets.only(bottom: 10),
          child: Text(l.t('tx.time'), style: Styles.section),
        ),
        PeriodGrid(
          periods: Period.values,
          value: _period,
          month: _month,
          onChanged: (period) async {
            if (period == Period.pickMonth) {
              final month = await pickMonth(context, ref, _month);
              if (month == null || !mounted) return;
              _month = month;
            }
            setState(() => _period = period);
          },
        ),
        if (_period == Period.custom) ...[
          const SizedBox(height: 8),
          ButtonRow(children: [day(l.t('common.from'), _from, (value) => _from = value), day(l.t('common.to'), _to, (value) => _to = value)]),
        ],
        title(l.t('tx.kind')),
        TileGrid(
          columns: 2,
          children: [
            for (final (value, label) in [(null, l.t('common.all')), ...kindOptions(l), ('refund', l.t('common.refund')), ('transfer', l.t('common.transfer'))])
              ChoiceChipBox(
                selected: _kind == value,
                onTap: () => setState(() {
                  _kind = value;
                  _categoryId = null;
                }),
                child: Text(label),
              ),
          ],
        ),
        title(l.t('common.wallet')),
        TileGrid(
          columns: 2,
          children: [
            for (final wallet in ref.watch(walletsNowProvider))
              ChoiceChipBox(
                pale: true,
                height: 56,
                selected: wallet.id == _walletId,
                onTap: () => setState(() => _walletId = wallet.id == _walletId ? null : wallet.id),
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: Row(
                    children: [
                      Tile(wallet.icon, color: wallet.color, size: 34),
                      const SizedBox(width: 10),
                      Expanded(child: Text(wallet.name, maxLines: 1, overflow: TextOverflow.ellipsis)),
                    ],
                  ),
                ),
              ),
          ],
        ),
        if (kinds.isNotEmpty) ...[
          title(l.t('common.category')),
          TileGrid(
            children: [
              for (final category in shown)
                GridChoice(
                  filled: true,
                  leading: Tile(category.icon, color: category.color, size: 38),
                  label: category.name,
                  selected: category.id == _categoryId,
                  onTap: () => setState(() => _categoryId = category.id == _categoryId ? null : category.id),
                ),
              if (shown.length < categories.length)
                GridChoice(
                  filled: true,
                  leading: const MoreTile(size: 38),
                  label: l.t('common.more'),
                  onTap: () => setState(() => _allCategories = true),
                )
              else
                GridChoice(
                  filled: true,
                  leading: const Tile('tag', color: '#5F6C78', size: 38),
                  label: l.t('common.uncategorized'),
                  selected: _categoryId == TransactionFilter.uncategorized,
                  onTap: () => setState(() => _categoryId = _categoryId == TransactionFilter.uncategorized ? null : TransactionFilter.uncategorized),
                ),
            ],
          ),
        ],
        title(l.t('common.amount')),
        ButtonRow(children: [amount(l.t('common.from'), _min, (value) => _min = value), amount(l.t('common.to'), _max, (value) => _max = value)]),
      ],
    );
  }
}

/// Periods as buttons, three in a row.
class PeriodGrid extends ConsumerWidget {
  /// Creates the buttons.
  const PeriodGrid({required this.periods, required this.value, required this.onChanged, this.month, super.key});

  /// The choices.
  final List<Period> periods;

  /// The chosen one.
  final Period value;

  /// Called with another choice.
  final ValueChanged<Period> onChanged;

  /// The month behind [Period.pickMonth], which names its button once chosen.
  final String? month;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return TileGrid(
      columns: 3,
      children: [
        for (final period in periods)
          ChoiceChipBox(
            selected: period == value,
            onTap: () => onChanged(period),
            child: FittedBox(
              fit: BoxFit.scaleDown,
              child: Text(period == Period.pickMonth && period == value && month != null ? l.month(month!) : l.t(period.key)),
            ),
          ),
      ],
    );
  }
}
