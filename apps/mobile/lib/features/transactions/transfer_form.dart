import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api.dart';
import '../../core/data.dart';
import '../../core/formula.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/form.dart';
import '../../ui/glyph.dart';
import '../../ui/keypad.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';

/// Saving a transfer, which asks first when it would leave the first wallet below zero.
mixin TransferSaving<W extends ConsumerStatefulWidget> on FormState<W> {
  /// Sends [body] with [send] and returns whether it was saved. [from] names the wallet the money leaves.
  Future<bool> saveTransfer(Json body, {required String from, required String done, required Future<Reply> Function(Api api, Json body) send}) async {
    Future<Reply?> attempt({required bool allowNegative}) => changes.run(
      (api) => send(api, {...body, 'allow_negative': allowNegative}),
      done: (_) => done,
      except: (error) => !allowNegative && error.code == 'WALLET_WOULD_BE_NEGATIVE',
    );
    try {
      return await attempt(allowNegative: false) != null;
    } on ApiError {
      if (!mounted) return false;
      final sure = await askSure(
        context,
        title: l.t('transfer.negativeAsk', {'name': from}),
        text: l.t('transfer.negativeText'),
        yes: l.t('transfer.anyway'),
        danger: false,
      );
      return sure && await attempt(allowNegative: true) != null;
    }
  }
}

/// The two wallets of a transfer side by side with a button that swaps them.
class TransferSides extends ConsumerWidget {
  /// Creates the boxes.
  const TransferSides({required this.from, required this.to, required this.onChanged, super.key});

  /// The wallet the money leaves.
  final Wallet? from;

  /// The wallet the money enters.
  final Wallet? to;

  /// Called with the ids of both wallets.
  final void Function(String? from, String? to) onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    Widget side(String label, Wallet? wallet, {required EdgeInsets padding, required void Function(String id) onPick}) => Expanded(
      child: Material(
        color: Palette.card,
        borderRadius: BorderRadius.circular(20),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: () async {
            final picked = await pickWallet(context, ref, value: wallet?.id, title: label);
            if (picked?.value case final id?) onPick(id);
          },
          child: Container(
            constraints: const BoxConstraints(minHeight: 74),
            padding: padding,
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label, style: Styles.small),
                const SizedBox(height: 4),
                Row(
                  children: [
                    Glyph(wallet?.icon ?? 'wallet', color: wallet?.color),
                    const SizedBox(width: 7),
                    Flexible(
                      child: Text(wallet?.name ?? '–', maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
    return Stack(
      alignment: Alignment.center,
      children: [
        Row(
          children: [
            // Picking the wallet of the other side swaps them.
            side(
              l.t('common.from'),
              from,
              padding: const EdgeInsets.only(left: 14, right: 26),
              onPick: (id) => onChanged(id, id == to?.id ? from?.id : to?.id),
            ),
            const SizedBox(width: 8),
            side(
              l.t('common.to'),
              to,
              padding: const EdgeInsets.only(left: 32, right: 10),
              onPick: (id) => onChanged(id == from?.id ? to?.id : from?.id, id),
            ),
          ],
        ),
        DecoratedBox(
          decoration: const BoxDecoration(color: Colors.white, shape: BoxShape.circle),
          child: Padding(
            padding: const EdgeInsets.all(4),
            child: IconButton(
              tooltip: l.t('transfer.swap'),
              style: IconButton.styleFrom(backgroundColor: Palette.soft, fixedSize: const Size.square(44)),
              onPressed: () => onChanged(to?.id, from?.id),
              icon: const Line(LineIcon.arrowLeftRight, size: 20, color: Palette.brand),
            ),
          ),
        ),
      ],
    );
  }
}

/// Shows a transfer and edits it in place. It never becomes an expense or income.
class EditTransferPage extends ConsumerStatefulWidget {
  /// Creates the screen for [transfer].
  const EditTransferPage(this.transfer, {super.key});

  /// The saved transfer.
  final Transfer transfer;

  @override
  ConsumerState<EditTransferPage> createState() => _EditTransferPageState();
}

class _EditTransferPageState extends FormState<EditTransferPage> with TransferSaving {
  Transfer get _saved => widget.transfer;

  late AmountInput _amount;
  late final TextEditingController _note = field(_saved.note);
  late String _from = _saved.fromWalletId;
  late String _to = _saved.toWalletId;
  late String _day = _saved.occurredOn;

  @override
  void prepare() => _amount = AmountInput.saved(_saved.amount, l.separators);

  @override
  String get snapshot => [_amount.text, _note.text, _from, _to, _day].join('|');

  /// Name of a wallet. A deleted wallet is no longer in the list, but the record still knows it.
  String _name(String id) =>
      ref.read(walletsNowProvider).where((wallet) => wallet.id == id).firstOrNull?.name ??
      (id == _saved.fromWalletId ? _saved.fromWalletName : _saved.toWalletName);

  Future<void> _save() async {
    if (!checkAmount(_amount) || !check(_from == _to ? 'err.SAME_WALLET' : null)) return;
    final body = {'from_wallet_id': _from, 'to_wallet_id': _to, 'amount': _amount.amount, 'occurred_on': _day, 'note': _note.text.trim()};
    if (await saveTransfer(
      body,
      from: _name(_from),
      done: l.t('transfer.updated'),
      send: (api, body) => api.patch('/transfers/${_saved.id}', body),
    )) {
      close();
    }
  }

  Future<void> _delete() async {
    if (!await askSure(context, title: l.t('transfer.deleteAsk'), yes: l.t('common.delete'))) return;
    final reply = await changes.run((api) => api.delete('/transfers/${_saved.id}'), done: (_) => l.t('transfer.deleted'));
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final wallets = ref.watch(walletsNowProvider);
    Widget side(String label, String id, void Function(String id) onPick) {
      final wallet = wallets.where((wallet) => wallet.id == id).firstOrNull;
      return FieldRow(
        label,
        leading: Tile(wallet?.icon ?? 'wallet', color: wallet?.color, size: 32),
        value: _name(id),
        onTap: () async {
          final picked = await pickWallet(context, ref, value: id, title: label);
          if (picked?.value case final id?) setState(() => onPick(id));
        },
      );
    }

    return guard(
      SheetPage(
        title: l.t('transfer.title'),
        leave: Leave.close,
        actions: [DeleteAction(label: l.t('common.delete'), onPressed: _delete)],
        header: AmountHeader(label: l.t('common.amount'), input: _amount, l: l, onChanged: (amount) => setState(() => _amount = amount)),
        bottom: MainButton(l.t('common.save'), onPressed: isDirty ? _save : null),
        children: [
          TextBox(label: l.t('common.note'), controller: _note, hint: l.t('common.optional'), maxLength: 500),
          const SizedBox(height: 14),
          CardBox(
            children: [
              side(l.t('common.from'), _from, (id) {
                if (id == _to) _to = _from;
                _from = id;
              }),
              side(l.t('common.to'), _to, (id) {
                if (id == _from) _from = _to;
                _to = id;
              }),
              FieldRow(
                l.t('common.date'),
                value: l.dayTitle(_day),
                onTap: () async {
                  final picked = await pickDay(context, value: _day);
                  if (picked != null) setState(() => _day = picked);
                },
              ),
            ],
          ),
          const SizedBox(height: 14),
          DayChips(value: _day, original: _saved.occurredOn, onChanged: (day) => setState(() => _day = day)),
          const SizedBox(height: 14),
          Text(l.t('tx.createdAt', {'time': l.instant(_saved.createdAt)}), textAlign: TextAlign.center, style: Styles.small),
        ],
      ),
    );
  }
}
