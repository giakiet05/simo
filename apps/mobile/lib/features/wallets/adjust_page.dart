import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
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

/// A wallet that opens the list of wallets when tapped.
class WalletCard extends ConsumerWidget {
  /// Creates the card.
  const WalletCard({required this.label, required this.wallet, required this.onChanged, super.key});

  /// What the wallet is for.
  final String label;

  /// The chosen wallet.
  final Wallet? wallet;

  /// Called with another wallet's id.
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(label, style: Styles.label),
        const SizedBox(height: 6),
        CardBox(
          children: [
            ListRow(
              leading: Tile(wallet?.icon ?? 'wallet', color: wallet?.color),
              title: wallet?.name ?? '–',
              detail: wallet == null ? null : l.money(wallet!.balance),
              trailing: const Line(LineIcon.chevronRight, size: 19, color: Palette.muted),
              onTap: () async {
                final picked = await pickWallet(context, ref, value: wallet?.id, title: label);
                if (picked?.value case final id?) onChanged(id);
              },
            ),
          ],
        ),
      ],
    );
  }
}

/// Sets the real balance of a wallet; the difference is recorded, not counted as spending.
class AdjustPage extends ConsumerStatefulWidget {
  /// Creates the form for the wallet with [walletId].
  const AdjustPage(this.walletId, {super.key});

  /// Id of the wallet.
  final String walletId;

  @override
  ConsumerState<AdjustPage> createState() => _AdjustPageState();
}

class _AdjustPageState extends FormState<AdjustPage> {
  late AmountInput _actual;
  late String _walletId = widget.walletId;
  late String _day = l.today;
  late final TextEditingController _note = field();

  @override
  void prepare() => _actual = AmountInput('', l.separators, max: maxBalance);

  @override
  String get snapshot => '${_actual.text}|${_note.text}';

  Future<void> _save(Wallet wallet) async {
    if (!check(_actual.value == null || _actual.isTooLarge ? _actual.problem : null)) return;
    final reply = await changes.run(
      (api) => api.post('/wallet-adjustments', {
        'id': id,
        'wallet_id': wallet.id,
        'actual_balance': _actual.amount,
        // Lets the server refuse when another device changed the wallet meanwhile.
        'expected_balance': wallet.balance,
        'occurred_on': _day,
        'note': _note.text.trim(),
      }),
      done: (_) => l.t('adjust.done'),
    );
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == _walletId).firstOrNull;
    final actual = _actual.value;
    final delta = actual == null || wallet == null ? null : actual - double.parse(wallet.balance);
    return guard(
      SheetPage(
        title: l.t('adjust.title'),
        leave: Leave.close,
        header: AmountHeader(
          autoOpen: true,
          label: l.t('adjust.actual'),
          input: _actual,
          l: l,
          onChanged: (amount) => setState(() => _actual = amount),
        ),
        bottom: MainButton(
          delta == null || delta == 0 ? l.t('common.save') : l.t(delta > 0 ? 'adjust.up' : 'adjust.down', {'amount': l.money(delta.abs())}),
          onPressed: wallet == null || delta == 0 ? null : () => _save(wallet),
        ),
        children: [
          WalletCard(label: l.t('common.wallet'), wallet: wallet, onChanged: (id) => setState(() => _walletId = id)),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(l.t('adjust.inApp'), value: l.money(wallet?.balance ?? 0)),
              FieldRow(l.t('adjust.delta'), value: delta == null ? '–' : l.signed(delta), valueColor: signColor(delta ?? 0)),
            ],
          ),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(
                l.t('common.date'),
                value: l.relative(_day),
                onTap: () async {
                  final picked = await pickDay(context, value: _day);
                  if (picked != null) setState(() => _day = picked);
                },
              ),
            ],
          ),
          const SizedBox(height: 14),
          TextBox(label: l.t('common.note'), controller: _note, hint: l.t('adjust.notePlaceholder'), maxLength: 500),
        ],
      ),
    );
  }
}

/// Shows an adjustment, which can only be deleted.
class AdjustmentPage extends ConsumerWidget {
  /// Creates the screen for [adjustment].
  const AdjustmentPage(this.adjustment, {super.key});

  /// The saved adjustment.
  final Adjustment adjustment;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    Future<void> remove() async {
      if (!await askSure(context, title: l.t('adjust.deleteAsk'), yes: l.t('common.delete'))) return;
      final reply = await ref
          .read(changesProvider)
          .run((api) => api.delete('/wallet-adjustments/${adjustment.id}'), done: (_) => l.t('adjust.deleted'));
      if (reply != null && context.mounted) Navigator.pop(context);
    }

    return SheetPage(
      title: l.t('move.adjust'),
      leave: Leave.close,
      actions: [DeleteAction(label: l.t('common.delete'), onPressed: remove)],
      header: HeaderFigure(l.t('common.amount'), l.signed(adjustment.delta)),
      children: [
        CardBox(
          children: [
            FieldRow(l.t('common.wallet'), value: adjustment.walletName),
            FieldRow(l.t('common.date'), value: l.relative(adjustment.occurredOn)),
            FieldRow(l.t('common.note'), value: adjustment.note.isEmpty ? l.t('common.none') : adjustment.note),
          ],
        ),
      ],
    );
  }
}
