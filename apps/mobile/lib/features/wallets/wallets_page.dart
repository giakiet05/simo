import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';
import '../debts/debts_page.dart';
import '../transactions/transaction_form.dart';
import '../transactions/transaction_rows.dart';
import '../transactions/transfer_form.dart';
import 'adjust_page.dart';
import 'wallet_form.dart';

/// Every wallet and the total.
class WalletsPage extends ConsumerWidget {
  /// Creates the screen.
  const WalletsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final wallets = ref.wallets;
    final data = wallets.value;
    return SheetPage(
      title: l.t('nav.wallets'),
      actions: [
        if ((data?.items.length ?? 0) > 1)
          IconAction(
            LineIcon.arrowLeftRight,
            label: l.t('transfer.title'),
            onPressed: () => openPage<void>(context, const AddTransactionPage(transfer: true)),
          ),
        IconAction(
          LineIcon.plus,
          label: l.t('wallet.add'),
          onPressed: () => openPage<void>(context, WalletForm(starter: data?.items.isEmpty ?? false)),
        ),
      ],
      header: HeaderFigure(l.t('wallet.total'), l.money(data?.totalAssets ?? 0)),
      children: [
        Load(
          wallets,
          heights: const [260],
          builder: (data) => data.items.isEmpty
              ? Empty(
                  l.t('wallet.none'),
                  child: MainButton(
                    l.t('wallet.add'),
                    icon: LineIcon.plus,
                    onPressed: () => openPage<void>(context, const WalletForm(starter: true)),
                  ),
                )
              : CardBox(children: [for (final wallet in data.items) _WalletRow(wallet, onTap: () => openPage<void>(context, WalletPage(wallet.id)))]),
        ),
      ],
    );
  }
}

class _WalletRow extends ConsumerWidget {
  const _WalletRow(this.wallet, {required this.onTap});

  final Wallet wallet;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 11),
        child: Row(
          children: [
            Tile(wallet.icon, color: wallet.color),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Flexible(
                        child: Text(wallet.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
                      ),
                      if (wallet.isDefault) Padding(padding: const EdgeInsets.only(left: 6), child: Pill.tiny(l.t('common.default'))),
                    ],
                  ),
                  if (wallet.excludeFromTotal) Text(l.t('wallet.excluded'), style: Styles.small),
                ],
              ),
            ),
            const SizedBox(width: 10),
            Text(l.money(wallet.balance), style: Styles.amount(l.money(wallet.balance), Styles.strong)),
          ],
        ),
      ),
    );
  }
}

const _sources = {
  'common.all': <String>[],
  'common.income': ['income'],
  'common.expense': ['expense'],
  'wallet.other': ['transfer_out', 'transfer_in', 'adjustment', 'debt_gave', 'debt_received'],
};

/// One wallet and its history.
class WalletPage extends ConsumerStatefulWidget {
  /// Creates the screen of the wallet with [id].
  const WalletPage(this.id, {super.key});

  /// Id of the wallet.
  final String id;

  @override
  ConsumerState<WalletPage> createState() => _WalletPageState();
}

class _WalletPageState extends ConsumerState<WalletPage> {
  String _filter = _sources.keys.first;

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final month = monthOf(l.today);
    final detail = ref.wallet(widget.id, month);
    final wallet = detail.value;
    final query = _sources[_filter]!.map((source) => 'source=$source').join('&');
    final path = '/wallets/${widget.id}/movements${query.isEmpty ? '' : '?$query'}';
    final history = ref.pages(path);
    return SheetPage(
      floating: wallet == null ? null : AddButton(walletId: wallet.id),
      title: wallet?.name ?? '',
      badge: wallet != null && wallet.isDefault ? l.t('common.default') : null,
      actions: [
        if (wallet != null)
          IconAction(
            LineIcon.pencil,
            label: l.t('wallet.edit'),
            onPressed: () => openPage<void>(context, WalletForm(wallet: wallet)),
          ),
      ],
      header: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          HeaderFigure(l.t('wallet.balance'), l.money(wallet?.balance ?? 0)),
          const SizedBox(height: 8),
          HeaderPair(
            (l.t('wallet.inflow', {'month': l.monthInline(month)}), l.signed(wallet?.inflow ?? 0)),
            (l.t('wallet.outflow', {'month': l.monthInline(month)}), l.flow('expense', wallet?.outflow ?? 0)),
            size: 15,
          ),
          const SizedBox(height: 14),
          ButtonRow(
            children: [
              if (ref.watch(walletsNowProvider).length > 1)
                MainButton(
                  l.t('transfer.title'),
                  icon: LineIcon.arrowLeftRight,
                  kind: ButtonKind.deep,
                  height: 46,
                  onPressed: wallet == null ? null : () => openPage<void>(context, AddTransactionPage(transfer: true, from: wallet.id)),
                ),
              MainButton(
                l.t('adjust.title'),
                icon: LineIcon.scale,
                kind: ButtonKind.deep,
                height: 46,
                onPressed: wallet == null ? null : () => openPage<void>(context, AdjustPage(wallet.id)),
              ),
            ],
          ),
        ],
      ),
      children: [
        Segmented(
          options: [for (final key in _sources.keys) (key, l.t(key))],
          value: _filter,
          onChanged: (filter) => setState(() => _filter = filter),
        ),
        const SizedBox(height: 4),
        Load(
          detail.hasError ? AsyncError<PageList>(detail.error!, StackTrace.empty) : history,
          heights: const [320],
          builder: (list) {
            final items = list.items(Movement.new);
            if (items.isEmpty) return Empty(l.t('common.empty'));
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ...groupByDay(items, l: l, dayOf: (item) => item.occurredOn, row: MovementRow.new),
                if (list.next != null) LoadMoreButton(path),
              ],
            );
          },
        ),
      ],
    );
  }
}

/// A button that loads the next page of a short list.
class LoadMoreButton extends ConsumerWidget {
  /// Creates the button for the list of [path].
  const LoadMoreButton(this.path, {super.key});

  /// Path of the list.
  final String path;

  @override
  Widget build(BuildContext context, WidgetRef ref) => Padding(
    padding: const EdgeInsets.only(top: 8),
    child: MainButton(ref.watch(l10nProvider).t('common.more'), kind: ButtonKind.soft, onPressed: ref.read(pagesProvider(path).notifier).more),
  );
}

/// One line of wallet history. Tapping opens the record behind it.
class MovementRow extends ConsumerWidget {
  /// Creates the row.
  const MovementRow(this.item, {super.key});

  /// The line.
  final Movement item;

  String _title(L10n l) {
    final name = {'name': item.title ?? ''};
    return switch (item.source) {
      'income' || 'expense' => item.note.isNotEmpty ? item.note : item.title ?? l.t('common.uncategorized'),
      'refund' => item.note.isNotEmpty ? item.note : '${l.t('common.refund')} · ${item.title ?? l.t('common.uncategorized')}',
      'transfer_out' => l.t('move.transferOut', name),
      'transfer_in' => l.t('move.transferIn', name),
      'adjustment' => l.t(item.delta.startsWith('-') ? 'move.adjustDown' : 'move.adjustUp'),
      'debt_gave' => l.t('move.debtGave', name),
      _ => l.t('move.debtReceived', name),
    };
  }

  String _detail(L10n l) {
    if (item.source == 'income' || item.source == 'expense' || item.source == 'refund') {
      return item.title ?? l.t('common.uncategorized');
    }
    if (item.note.isNotEmpty) return item.note;
    return l.t(switch (item.source.split('_').first) {
      'transfer' => 'common.transfer',
      'adjustment' => 'move.adjust',
      _ => 'nav.debts',
    });
  }

  Widget get _icon => switch (item.source.split('_').first) {
    'income' || 'expense' || 'refund' => Tile(item.categoryIcon, color: item.categoryColor),
    'debt' => const Tile('money', color: '#5F6C78'),
    'transfer' => const Tile('transfer'),
    _ => const Tile('wallet', color: '#0B6F67'),
  };

  Future<void> _open(BuildContext context, WidgetRef ref) async {
    if (item.source.startsWith('debt')) return openPage<void>(context, const DebtsPage());
    final kind = switch (item.source) {
      'adjustment' => 'wallet-adjustments',
      'income' || 'expense' || 'refund' => 'transactions',
      _ => 'transfers',
    };
    final reply = await ref.read(changesProvider).load('/$kind/${item.sourceId}');
    if (reply == null || !context.mounted) return;
    final json = reply as Json;
    await openPage<void>(context, switch (kind) {
      'transactions' => EditTransactionPage(Transaction(json)),
      'transfers' => EditTransferPage(Transfer(json)),
      _ => AdjustmentPage(Adjustment(json)),
    });
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    // Only income, spending and refunds have a sign and a color; the title says where other money went.
    final counts = item.source == 'income' || item.source == 'expense' || item.source == 'refund';
    return ListRow(
      leading: _icon,
      title: _title(l),
      detail: _detail(l),
      amount: counts ? l.signed(item.delta) : l.money(double.parse(item.delta).abs()),
      amountColor: kindColor(item.source),
      onTap: () => _open(context, ref),
    );
  }
}
