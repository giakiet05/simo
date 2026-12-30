import 'package:flutter/material.dart' hide FormState;
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/formula.dart';
import '../../core/ids.dart';
import '../../core/l10n.dart';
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
import 'transfer_form.dart';

/// The two kinds of a transaction with their names.
List<(String, String)> kindOptions(L10n l) => [('expense', l.t('common.expense')), ('income', l.t('common.income'))];

String _categoryKind(String kind) => kind == 'income' ? 'income' : 'expense';

/// Adds an expense, an income or a transfer with the calculator always open.
class AddTransactionPage extends ConsumerStatefulWidget {
  /// Creates the screen. [transfer] opens it on transfers. The other values are only
  /// preselected, the user can still change them.
  const AddTransactionPage({this.transfer = false, this.from, this.to, this.initialAmount, this.kind = 'expense', this.categoryId, super.key});

  /// Whether transfers show first.
  final bool transfer;

  /// Id of the wallet, for a transfer the one the money leaves.
  final String? from;

  /// Id of the destination wallet for a transfer.
  final String? to;

  /// Pre-filled decimal amount text.
  final String? initialAmount;

  /// 'expense' or 'income', the kind of [categoryId].
  final String kind;

  /// Id of the category.
  final String? categoryId;

  @override
  ConsumerState<AddTransactionPage> createState() => _AddTransactionPageState();
}

class _AddTransactionPageState extends FormState<AddTransactionPage> with TransferSaving {
  late String _kind = widget.transfer ? 'transfer' : widget.kind;
  late AmountInput _amount;
  late String? _categoryId = widget.categoryId;
  late String? _walletId = widget.from;
  late String? _targetId = widget.to;
  String? _day;
  String? _effectiveMonth;
  late final TextEditingController _note = field();

  @override
  void prepare() {
    final initial = widget.initialAmount;
    _amount = initial != null && initial.isNotEmpty ? AmountInput.saved(initial, l.separators) : AmountInput('', l.separators);
  }

  @override
  String get snapshot => '${_amount.text}|${_note.text}';

  bool get _moving => _kind == 'transfer';
  bool get _refunding => _kind == 'refund';

  /// The chosen wallet and the one a transfer goes to.
  ({Wallet? from, Wallet? to}) _wallets(List<Wallet> all) {
    Wallet? from;
    if (_walletId != null) {
      from = all.where((wallet) => wallet.id == _walletId).firstOrNull;
    }
    if (from == null) {
      final fallback = defaultWallet(all);
      from = (_targetId != null && fallback?.id == _targetId) ? all.where((wallet) => wallet.id != _targetId).firstOrNull ?? fallback : fallback;
    }
    final others = all.where((wallet) => wallet.id != from?.id);
    return (from: from, to: others.where((wallet) => wallet.id == _targetId).firstOrNull ?? others.firstOrNull);
  }

  Future<bool> _store(double amount) async {
    final (:from, :to) = _wallets(ref.read(walletsNowProvider));
    final (note, day) = (_note.text.trim(), _day ?? l.today);
    if (_moving) {
      if (from == null || to == null) return false;
      return saveTransfer(
        {'id': id, 'from_wallet_id': from.id, 'to_wallet_id': to.id, 'amount': _amount.amount, 'occurred_on': day, 'note': note},
        from: from.name,
        done: l.t('transfer.done', {'amount': l.money(amount), 'name': to.name}),
        send: (api, body) => api.post('/transfers', body),
      );
    }
    final reply = await changes.run(
      (api) => api.post('/transactions', {
        'id': id,
        'kind': _kind,
        'amount': _amount.amount,
        'formula': _amount.formula,
        'note': note,
        'category_id': _categoryId,
        'wallet_id': from?.id,
        'occurred_on': day,
        if (_refunding) 'effective_month': _effectiveMonth ?? monthOf(day),
      }),
      done: (_) => l.t('tx.saved', {'amount': l.money(amount)}),
    );
    return reply != null;
  }

  Future<void> _save({required bool another}) async {
    if (!checkAmount(_amount) || !await _store(_amount.value!) || !mounted) return;
    if (!another) return close();
    setState(() {
      id = newId();
      _amount = AmountInput('', l.separators);
      _note.clear();
      markSaved();
    });
  }

  /// The first categories in the user's order, with the chosen one always among them.
  List<Category> _shortcuts(List<Category> all) {
    final result = all.take(4).toList();
    final chosen = all.where((category) => category.id == _categoryId).firstOrNull;
    if (chosen != null && !result.any((category) => category.id == chosen.id)) result.last = chosen;
    return result;
  }

  Widget _categories(L10n l) => TileGrid(
    columns: 5,
    gap: 2,
    children: [
      for (final category in _shortcuts(ref.watch(categoriesNowProvider(_categoryKind(_kind)))))
        GridChoice(
          leading: Tile(category.icon, color: category.color),
          label: category.name,
          selected: category.id == _categoryId,
          onTap: () => setState(() => _categoryId = category.id == _categoryId ? null : category.id),
        ),
      GridChoice(
        leading: const MoreTile(),
        label: l.t('tx.allCategories'),
        onTap: () async {
          final picked = await pickCategory(context, ref, kind: _categoryKind(_kind), value: _categoryId);
          if (picked != null) setState(() => _categoryId = picked.value);
        },
      ),
    ],
  );

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final wallets = ref.watch(walletsNowProvider);
    final (:from, :to) = _wallets(wallets);
    final note = TextBox(controller: _note, hint: l.t(_moving ? 'transfer.notePlaceholder' : 'tx.notePlaceholder'), maxLength: 500);
    return guard(
      SheetPage(
        titleBar: SizedBox(
          height: 60,
          child: Row(
            children: [
              Transform.translate(
                offset: const Offset(-12, 0),
                child: IconAction(LineIcon.x, label: l.t('common.close'), onPressed: () => Navigator.maybePop(context)),
              ),
              Expanded(
                child: Segmented(
                  onHeader: true,
                  // Moving money needs two wallets.
                  options: [...kindOptions(l), ('refund', l.t('common.refund')), if (_moving || wallets.length > 1) ('transfer', l.t('common.transfer'))],
                  value: _kind,
                  onChanged: (kind) => setState(() {
                    if (_categoryKind(kind) != _categoryKind(_kind)) {
                      _categoryId = kind == widget.kind ? widget.categoryId : null;
                    }
                    _kind = kind;
                  }),
                ),
              ),
              const SizedBox(width: 6),
            ],
          ),
        ),
        header: AmountDisplay(_amount, l: l),
        body: LayoutBuilder(
          builder: (context, box) {
            final typing = MediaQuery.viewInsetsOf(context).bottom > 0;
            // Keys shrink on short phones so that saving never needs scrolling.
            final keyHeight = ((box.maxHeight - 304) / 5 - 6).clamp(40.0, 66.0);
            return ListView(
              padding: const EdgeInsets.fromLTRB(20, 16, 20, 16),
              children: [
                const OfflineBanner(),
                DayChips(
                  value: _day ?? l.today,
                  onChanged: (day) => setState(() {
                    final prevDay = _day ?? l.today;
                    if (_effectiveMonth == monthOf(prevDay)) _effectiveMonth = monthOf(day);
                    _day = day;
                  }),
                ),
                if (_refunding) ...[
                  const SizedBox(height: 8),
                  _RefundMonthRow(
                    day: _day ?? l.today,
                    value: _effectiveMonth ?? monthOf(_day ?? l.today),
                    onChanged: (month) => setState(() => _effectiveMonth = month),
                  ),
                ],
                const SizedBox(height: 8),
                if (_moving) ...[
                  TransferSides(
                    from: from,
                    to: to,
                    onChanged: (from, to) => setState(() {
                      _walletId = from;
                      _targetId = to;
                    }),
                  ),
                  const SizedBox(height: 8),
                  note,
                ] else ...[
                  _categories(l),
                  const SizedBox(height: 8),
                  Row(
                    children: [
                      ConstrainedBox(
                        constraints: BoxConstraints(maxWidth: box.maxWidth * 0.4),
                        child: ChipButton(
                          leading: Glyph(from?.icon ?? 'wallet', color: from?.color),
                          label: from?.name ?? l.t('common.wallet'),
                          fits: true,
                          onTap: () async {
                            final picked = await pickWallet(context, ref, value: from?.id);
                            if (picked != null) setState(() => _walletId = picked.value);
                          },
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(child: note),
                    ],
                  ),
                ],
                if (!typing) ...[
                  // Far enough from the wallet and the note that a thumb never hits them by mistake.
                  const SizedBox(height: 20),
                  Keypad(input: _amount, onChanged: (amount) => setState(() => _amount = amount), currency: l.currency, keyHeight: keyHeight),
                ],
              ],
            );
          },
        ),
        bottom: ButtonRow(
          children: [
            MainButton(l.t('common.saveNext'), kind: ButtonKind.soft, onPressed: () => _save(another: true)),
            MainButton(l.t('common.save'), onPressed: () => _save(another: false)),
          ],
        ),
      ),
    );
  }
}

/// The gray tile that opens the whole list.
class MoreTile extends StatelessWidget {
  /// Creates the tile.
  const MoreTile({this.size = 40, super.key});

  /// Width and height.
  final double size;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: BoxDecoration(color: const Color(0xFFE8EBEC), borderRadius: BorderRadius.circular(size * 0.34)),
    child: Line(LineIcon.layoutGrid, size: size * 0.5, color: Palette.muted),
  );
}

/// A pale button with an icon, a value and an arrow.
class ChipButton extends StatelessWidget {
  /// Creates the button.
  const ChipButton({required this.leading, required this.label, required this.onTap, this.fits = false, super.key});

  /// The icon.
  final Widget leading;

  /// The value.
  final String label;

  /// Opens the choice.
  final VoidCallback onTap;

  /// As wide as its words instead of all the room there is.
  final bool fits;

  @override
  Widget build(BuildContext context) => Material(
    color: Palette.card,
    borderRadius: BorderRadius.circular(18),
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: onTap,
      child: SizedBox(
        height: 46,
        child: Row(
          mainAxisSize: fits ? MainAxisSize.min : MainAxisSize.max,
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            const SizedBox(width: 10),
            leading,
            const SizedBox(width: 8),
            Flexible(
              child: Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: Styles.section.copyWith(fontWeight: FontWeight.w500),
              ),
            ),
            const SizedBox(width: 8),
            const Line(LineIcon.chevronDown, size: 15),
            const SizedBox(width: 10),
          ],
        ),
      ),
    ),
  );
}

/// Shows a transaction and edits it in place.
class EditTransactionPage extends ConsumerStatefulWidget {
  /// Creates the screen for [transaction].
  const EditTransactionPage(this.transaction, {super.key});

  /// The saved transaction.
  final Transaction transaction;

  @override
  ConsumerState<EditTransactionPage> createState() => _EditTransactionPageState();
}

class _EditTransactionPageState extends FormState<EditTransactionPage> {
  Transaction get _saved => widget.transaction;

  late String _kind = _saved.kind;
  late AmountInput _amount;
  late final TextEditingController _note = field(_saved.note);
  late String? _categoryId = _saved.categoryId;
  late String _walletId = _saved.walletId;
  late String _day = _saved.occurredOn;
  late String _effectiveMonth = _saved.effectiveMonth ?? monthOf(_saved.occurredOn);

  @override
  void prepare() => _amount = AmountInput.saved(_saved.amount, l.separators, formula: _saved.formula);

  @override
  String get snapshot => [_kind, _amount.text, _note.text, _categoryId, _walletId, _day, _effectiveMonth].join('|');

  Future<void> _save() async {
    if (!checkAmount(_amount)) return;
    final reply = await changes.run(
      (api) => api.patch('/transactions/${_saved.id}', {
        'kind': _kind,
        'amount': _amount.amount,
        'formula': _amount.formula,
        'note': _note.text.trim(),
        'category_id': _categoryId,
        'wallet_id': _walletId,
        'occurred_on': _day,
        'effective_month': _kind == 'refund' ? _effectiveMonth : null,
      }),
      done: (_) => l.t('tx.updated'),
    );
    if (reply != null) close();
  }

  Future<void> _delete() async {
    if (!await askSure(context, title: l.t('tx.deleteAsk'), yes: l.t('common.delete'))) return;
    final reply = await changes.run((api) => api.delete('/transactions/${_saved.id}'), done: (_) => l.t('tx.deleted'));
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final category = ref.watch(categoriesNowProvider(_categoryKind(_kind))).where((category) => category.id == _categoryId).firstOrNull;
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == _walletId).firstOrNull;
    // A deleted wallet or category is no longer in the lists, but the record still knows it.
    final sameCategory = _categoryId == _saved.categoryId;
    return guard(
      SheetPage(
        title: l.t('tx.title'),
        leave: Leave.close,
        actions: [DeleteAction(label: l.t('common.delete'), onPressed: _delete)],
        header: AmountHeader(label: l.t('common.amount'), input: _amount, l: l, onChanged: (amount) => setState(() => _amount = amount)),
        bottom: MainButton(l.t('common.save'), onPressed: isDirty ? _save : null),
        children: [
          Segmented(
            options: [...kindOptions(l), ('refund', l.t('common.refund'))],
            value: _kind,
            onChanged: (kind) => setState(() {
              if (_categoryKind(kind) != _categoryKind(_kind)) {
                _categoryId = kind == _saved.kind ? _saved.categoryId : null;
              }
              _kind = kind;
            }),
          ),
          const SizedBox(height: 14),
          TextBox(label: l.t('common.content'), controller: _note, hint: l.t('common.optional'), maxLength: 500),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(
                l.t('common.category'),
                leading: Tile(
                  category?.icon ?? (sameCategory ? _saved.categoryIcon : null),
                  color: category?.color ?? (sameCategory ? _saved.categoryColor : null),
                  size: 32,
                ),
                value: category?.name ?? (sameCategory ? _saved.categoryName : null) ?? l.t('common.uncategorized'),
                onTap: () async {
                  final picked = await pickCategory(context, ref, kind: _categoryKind(_kind), value: _categoryId);
                  if (picked != null) setState(() => _categoryId = picked.value);
                },
              ),
              FieldRow(
                l.t('common.wallet'),
                leading: Tile(wallet?.icon ?? _saved.walletIcon ?? 'wallet', color: wallet?.color ?? _saved.walletColor, size: 32),
                value: wallet?.name ?? _saved.walletName,
                onTap: () async {
                  final picked = await pickWallet(context, ref, value: _walletId);
                  if (picked?.value case final id?) setState(() => _walletId = id);
                },
              ),
              FieldRow(
                l.t('common.date'),
                value: l.dayTitle(_day),
                onTap: () async {
                  final picked = await pickDay(context, value: _day);
                  if (picked != null) {
                    setState(() {
                      if (_effectiveMonth == monthOf(_day)) _effectiveMonth = monthOf(picked);
                      _day = picked;
                    });
                  }
                },
              ),
              if (_kind == 'refund')
                FieldRow(
                  l.t('tx.refundMonth'),
                  value: l.month(_effectiveMonth),
                  onTap: () async {
                    final picked = await pickMonth(context, ref, _effectiveMonth);
                    if (picked != null) setState(() => _effectiveMonth = picked);
                  },
                ),
            ],
          ),
          const SizedBox(height: 14),
          DayChips(
            value: _day,
            original: _saved.occurredOn,
            onChanged: (day) => setState(() {
              if (_effectiveMonth == monthOf(_day)) _effectiveMonth = monthOf(day);
              _day = day;
            }),
          ),
          if (_kind == 'refund') ...[
            const SizedBox(height: 10),
            _RefundMonthRow(day: _day, value: _effectiveMonth, onChanged: (month) => setState(() => _effectiveMonth = month)),
          ],
          const SizedBox(height: 14),
          Text(l.t('tx.createdAt', {'time': l.instant(_saved.createdAt)}), textAlign: TextAlign.center, style: Styles.small),
        ],
      ),
    );
  }
}

/// Quick selector for the spending month a refund applies to.
class _RefundMonthRow extends ConsumerWidget {
  const _RefundMonthRow({required this.day, required this.value, required this.onChanged});

  final String day;
  final String value;
  final ValueChanged<String> onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final current = monthOf(day);
    final previous = addMonths(current, -1);
    final custom = value != current && value != previous;
    return Row(
      children: [
        Expanded(
          child: ChoiceChipBox(
            pale: true,
            height: 38,
            selected: value == current,
            onTap: () => onChanged(current),
            child: Text(l.t('tx.thisMonth'), maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
        ),
        const SizedBox(width: 6),
        Expanded(
          child: ChoiceChipBox(
            pale: true,
            height: 38,
            selected: value == previous,
            onTap: () => onChanged(previous),
            child: Text(l.t('tx.lastMonth'), maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
        ),
        const SizedBox(width: 6),
        Expanded(
          child: ChoiceChipBox(
            pale: true,
            height: 38,
            selected: custom,
            onTap: () async {
              final picked = await pickMonth(context, ref, value);
              if (picked != null) onChanged(picked);
            },
            child: Text(custom ? l.monthTick(value) : l.t('tx.pickMonth'), maxLines: 1, overflow: TextOverflow.ellipsis),
          ),
        ),
      ],
    );
  }
}

/// The yellow button that adds a transaction.
class AddButton extends ConsumerWidget {
  /// Creates the button. The form opens with the given values already chosen.
  const AddButton({this.walletId, this.kind = 'expense', this.categoryId, super.key});

  /// Id of the wallet, or null for the default one.
  final String? walletId;

  /// 'expense' or 'income'.
  final String kind;

  /// Id of the category, or null for none.
  final String? categoryId;

  @override
  Widget build(BuildContext context, WidgetRef ref) => SizedBox.square(
    dimension: 58,
    child: FloatingActionButton(
      heroTag: null,
      tooltip: ref.watch(l10nProvider).t('tx.add'),
      backgroundColor: Palette.yellow,
      elevation: 4,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(20)),
      onPressed: () {
        HapticFeedback.lightImpact();
        openPage<void>(context, AddTransactionPage(from: walletId, kind: kind, categoryId: categoryId));
      },
      child: const Line(LineIcon.plus, size: 26, width: 2.6),
    ),
  );
}
