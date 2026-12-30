import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';
import 'transaction_form.dart';
import 'transfer_form.dart';

/// The words that name a transaction.
String transactionTitle(Transaction item, L10n l) {
  if (item.note.isNotEmpty) return item.note;
  if (item.isTransfer) return l.t('common.transfer');
  final category = item.categoryName ?? l.t('common.uncategorized');
  return item.isRefund ? '${l.t('common.refund')} · $category' : category;
}

/// Income is green, expenses are red, refunds are blue. Money that only moves has no color.
Color? kindColor(String kind) => switch (kind) {
  'income' => Palette.income,
  'refund' => Palette.refund,
  'expense' => Palette.expense,
  _ => null,
};

/// The amount of a transaction. Money that only moves has no sign.
String transactionAmount(Transaction item, L10n l) => item.isTransfer ? l.money(item.amount) : l.flow(item.kind, item.amount);

/// The icon of a transaction: its category, or two arrows for a transfer.
Widget transactionTile(Transaction item, {double size = 40}) =>
    item.isTransfer ? Tile('transfer', size: size) : Tile(item.categoryIcon, color: item.categoryColor, size: size);

/// Opens the form of a transaction or transfer.
Future<void> openTransaction(BuildContext context, Transaction item) =>
    openPage<void>(context, item.isTransfer ? EditTransferPage(item.transfer) : EditTransactionPage(item));

/// The two wallets of a transfer in small words.
class _Route extends StatelessWidget {
  const _Route(this.item);

  final Transaction item;

  Widget _wallet(String name, String? icon, String? color) => Flexible(
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Glyph(icon ?? 'wallet', color: color, size: 14),
        const SizedBox(width: 5),
        Flexible(
          child: Text(name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.small),
        ),
      ],
    ),
  );

  @override
  Widget build(BuildContext context) => Row(
    children: [
      _wallet(item.walletName, item.walletIcon, item.walletColor),
      const Padding(
        padding: EdgeInsets.symmetric(horizontal: 6),
        child: Line(LineIcon.arrowRight, size: 13, color: Palette.muted),
      ),
      _wallet(item.toWalletName ?? '', item.toWalletIcon, item.toWalletColor),
    ],
  );
}

/// One transaction of a list. Tapping opens it.
class TransactionRow extends ConsumerWidget {
  /// Creates the row. [dated] shows the day instead of the wallet.
  const TransactionRow(this.item, {this.dated = false, this.hidden = false, this.leading, this.onTap, this.onLongPress, super.key});

  /// The transaction.
  final Transaction item;

  /// Shows the day instead of the wallet.
  final bool dated;

  /// Whether amounts are masked.
  final bool hidden;

  /// Replaces the category icon.
  final Widget? leading;

  /// Replaces opening the transaction.
  final VoidCallback? onTap;

  /// Starts selecting.
  final VoidCallback? onLongPress;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final refundTag = item.isRefund && item.effectiveMonth != null && item.effectiveMonth != monthOf(item.occurredOn)
        ? l.t('tx.refundFor', {'month': l.monthTick(item.effectiveMonth!)})
        : null;
    final baseDetail = dated ? l.relative(item.occurredOn) : item.walletName;
    final detail = refundTag == null ? baseDetail : '$baseDetail · $refundTag';
    return ListRow(
      leading: leading ?? transactionTile(item),
      title: transactionTitle(item, l),
      titleLines: 2,
      detail: detail,
      below: dated || !item.isTransfer ? null : _Route(item),
      detailIcon: dated ? null : Glyph(item.walletIcon ?? 'wallet', color: item.walletColor, size: 14),
      amount: hidden ? hiddenAmount : transactionAmount(item, l),
      amountColor: hidden ? null : kindColor(item.kind),
      onTap: onTap ?? () => openTransaction(context, item),
      onLongPress: onLongPress,
    );
  }
}

/// Shown instead of amounts while they are hidden.
const hiddenAmount = '••••••';

/// The title of a day.
class DayHeader extends StatelessWidget {
  /// Creates the title.
  const DayHeader(this.title, {super.key});

  /// The day.
  final String title;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 12, bottom: 4),
    child: Semantics(header: true, child: Text(title, style: Styles.section)),
  );
}

/// The title of a month or a year in the middle of the list, with what it adds up to.
class PeriodHeader extends ConsumerWidget {
  /// Creates the title. A [year] has a darker background so it is not mistaken for a month.
  const PeriodHeader(this.title, {required this.totals, this.year = false, super.key});

  /// The month or year.
  final String title;

  /// Income and expenses, or null while they are unknown.
  final Totals? totals;

  /// Whether it is a year.
  final bool year;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Container(
      margin: EdgeInsets.only(top: year ? 6 : 10, bottom: year ? 0 : 6),
      padding: EdgeInsets.symmetric(vertical: year ? 9 : 8, horizontal: 12),
      decoration: BoxDecoration(color: year ? Palette.year : Palette.month, borderRadius: BorderRadius.circular(20)),
      child: Column(
        children: [
          Semantics(header: true, child: Text(title, style: year ? Styles.title : Styles.heading)),
          if (totals case final totals?)
            Wrap(
              spacing: 14,
              alignment: WrapAlignment.center,
              children: [
                for (final (kind, amount, color) in [('expense', totals.expense, Palette.lossInk), ('income', totals.income, Palette.gainInk)])
                  if (double.parse(amount) != 0) Text(l.shortFlow(kind, amount), style: Styles.strong.copyWith(color: color)),
              ],
            ),
        ],
      ),
    );
  }
}

/// Puts rows under their days. [dayOf] reads the day of an item.
///
/// With [totals], keyed by month (2026-12) and year (2026), the days also stand under
/// their months and years.
List<Widget> groupByDay<T>(
  List<T> items, {
  required String Function(T) dayOf,
  required Widget Function(T) row,
  required L10n l,
  Map<String, Totals>? totals,
}) {
  final result = <Widget>[];
  var current = '';
  for (final item in items) {
    final day = dayOf(item);
    if (totals != null) {
      final year = day.substring(0, 4);
      final month = monthOf(day);
      if (!current.startsWith(year)) result.add(PeriodHeader(year, year: true, totals: totals[year]));
      if (!current.startsWith(month)) result.add(PeriodHeader(l.monthName(month), totals: totals[month]));
    }
    if (day != current) result.add(DayHeader(l.dayTitle(day, withYear: totals == null)));
    current = day;
    result.add(row(item));
  }
  return result;
}

/// The totals of every month and year on the loaded pages, for [groupByDay].
Map<String, Totals> periodTotals(PageList list) => {
  for (final page in list.pages) ...{
    for (final item in listOf(page['months'], (json) => json)) item['month'] as String: Totals(item),
    for (final item in listOf(page['years'], (json) => json)) '${item['year']}': Totals(item),
  },
};

/// Loads the next page once it is built, which happens when the end of the list comes near.
class LoadMore extends ConsumerStatefulWidget {
  /// Creates the end of the list of [path].
  const LoadMore(this.path, {super.key});

  /// Path of the list.
  final String path;

  @override
  ConsumerState<LoadMore> createState() => _LoadMoreState();
}

class _LoadMoreState extends ConsumerState<LoadMore> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) ref.read(pagesProvider(widget.path).notifier).more();
    });
  }

  @override
  Widget build(BuildContext context) =>
      TextButton(onPressed: ref.read(pagesProvider(widget.path).notifier).more, child: Text(ref.watch(l10nProvider).t('common.more')));
}
