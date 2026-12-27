import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/formula.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/keypad.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import 'receipt.dart';

/// Full-screen editor for reviewing and modifying a scanned receipt before saving.
class ReceiptPage extends ConsumerStatefulWidget {
  /// Creates the edit screen.
  const ReceiptPage({required this.actionId, required this.payload, super.key});

  /// Pending action id to confirm.
  final String actionId;

  /// Initial receipt payload from the card.
  final ReceiptPayload payload;

  @override
  ConsumerState<ReceiptPage> createState() => _ReceiptPageState();
}

class _ReceiptPageState extends ConsumerState<ReceiptPage> {
  late final ReceiptDraft _initial = widget.payload.toDraft();
  late ReceiptDraft _draft = _initial;
  late final TextEditingController _shop = TextEditingController(text: _draft.shop);
  bool _saving = false;

  bool get _dirty => jsonEncode(_initial.toArguments()) != jsonEncode(_draft.toArguments());

  @override
  void dispose() {
    _shop.dispose();
    super.dispose();
  }

  Future<bool> _confirmDiscard() async {
    if (!_dirty) return true;
    final l = ref.read(l10nProvider);
    return askSure(
      context,
      title: l.t('common.discard'),
      text: l.t('common.discardText'),
      yes: l.t('common.discardYes'),
      no: l.t('common.keepEditing'),
    );
  }

  Future<void> _pickWallet() async {
    final picked = await pickWallet(context, ref, value: _draft.walletId);
    if (picked != null && picked.value != null && mounted) {
      setState(() => _draft = _draft.copyWith(walletId: picked.value));
    }
  }

  Future<void> _pickDay() async {
    final picked = await pickDay(context, value: _draft.occurredOn);
    if (picked != null && mounted) {
      setState(() => _draft = _draft.copyWith(occurredOn: picked));
    }
  }

  Future<void> _editAmount({required String title, required String current, required ValueChanged<String> onSave}) async {
    final l = ref.read(l10nProvider);
    final result = await askAmount(
      context,
      title: title,
      initial: AmountInput.saved(parseAmount(current) > 0 ? current : null, l.separators),
      optional: true,
    );
    if (result != null && mounted) {
      onSave(result.amount ?? '0');
    }
  }

  Future<void> _editItem(int? index) async {
    final l = ref.read(l10nProvider);
    final categories = ref.read(categoriesNowProvider(_draft.kind));
    final existing = index == null ? const ReceiptLine(name: '', amount: '') : _draft.lines[index];
    final result = await showSheet<_ItemResult>(
      context,
      title: l.t(index == null ? 'receipt.addItem' : 'receipt.item'),
      builder: (context) => _ItemEditor(initial: existing, categories: categories, canDelete: index != null && _draft.lines.length > 1),
    );
    if (result == null || !mounted) return;
    setState(() {
      final next = List.of(_draft.lines);
      if (result.deleted && index != null) {
        next.removeAt(index);
      } else if (result.line != null) {
        if (index == null) {
          next.add(result.line!);
        } else {
          next[index] = result.line!;
        }
      }
      _draft = _draft.copyWith(lines: next);
    });
  }

  Future<void> _save() async {
    final totals = draftTotals(_draft);
    if (_saving || _draft.lines.isEmpty || totals.total <= 0) return;
    setState(() => _saving = true);
    final l = ref.read(l10nProvider);
    final reply = await ref
        .read(changesProvider)
        .run((api) => api.post('/ai/actions/${widget.actionId}/confirm', {'arguments': _draft.toArguments()}), done: (_) => l.t('ai.saved'));
    if (!mounted) return;
    setState(() => _saving = false);
    if (reply != null) Navigator.pop(context, reply.data as Json);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final wallets = ref.watch(walletsNowProvider);
    final categories = ref.watch(categoriesNowProvider(_draft.kind));
    final walletName = wallets.where((w) => w.id == _draft.walletId).firstOrNull?.name ?? widget.payload.wallet.name;
    final catById = {for (final c in categories) c.id: c};
    final totals = draftTotals(_draft);
    final fix = suggestFix(totals);
    final valid =
        _draft.lines.isNotEmpty && _draft.lines.every((line) => line.name.trim().isNotEmpty && parseAmount(line.amount) > 0) && totals.total > 0;

    return PopScope(
      canPop: !_dirty,
      onPopInvokedWithResult: (didPop, _) async {
        if (didPop) return;
        if (await _confirmDiscard() && context.mounted) Navigator.pop(context);
      },
      child: SheetPage(
        titleBar: SizedBox(
          height: 52,
          child: Row(
            children: [
              Transform.translate(
                offset: const Offset(-12, 0),
                child: IconAction(
                  LineIcon.chevronLeft,
                  label: l.t('common.back'),
                  onPressed: () async {
                    if (await _confirmDiscard() && context.mounted) Navigator.pop(context);
                  },
                ),
              ),
              Expanded(
                child: Text(l.t('receipt.edit'), style: Styles.title.copyWith(color: Colors.white)),
              ),
            ],
          ),
        ),
        body: Column(
          children: [
            Expanded(
              child: ListView(
                padding: const EdgeInsets.fromLTRB(16, 16, 16, 24),
                children: [
                  TextField(
                    controller: _shop,
                    maxLength: 100,
                    onChanged: (value) => setState(() => _draft = _draft.copyWith(shop: value)),
                    decoration: InputDecoration(
                      labelText: l.t('receipt.shop'),
                      counterText: '',
                      filled: true,
                      fillColor: Palette.card,
                      border: OutlineInputBorder(borderRadius: BorderRadius.circular(18), borderSide: BorderSide.none),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Expanded(
                        child: _MetaPill(icon: LineIcon.wallet, label: walletName, onTap: _pickWallet),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: _MetaPill(icon: LineIcon.calendar, label: l.relative(_draft.occurredOn), onTap: _pickDay),
                      ),
                    ],
                  ),
                  if (fix != null) ...[
                    const SizedBox(height: 12),
                    _MismatchBanner(fix: fix, l: l, onApply: () => setState(() => _draft = applyFix(_draft, fix, l.t('receipt.itemName')))),
                  ],
                  const SizedBox(height: 16),
                  Row(
                    children: [
                      Expanded(child: Text('${l.t('receipt.itemName')} (${_draft.lines.length})', style: Styles.section)),
                      TextButton.icon(
                        onPressed: () => _editItem(null),
                        icon: const Line(LineIcon.plus, size: 16, color: Palette.brand),
                        label: Text(l.t('receipt.addItem')),
                      ),
                    ],
                  ),
                  const SizedBox(height: 6),
                  for (final (index, line) in _draft.lines.indexed)
                    _LineTile(line: line, category: line.categoryId == null ? null : catById[line.categoryId], l: l, onTap: () => _editItem(index)),
                  const SizedBox(height: 14),
                  _AmountRow(
                    label: l.t('receipt.discount'),
                    value: l.money(formatDecimal(totals.discount)),
                    onTap: () => _editAmount(
                      title: l.t('receipt.discount'),
                      current: _draft.discount,
                      onSave: (value) => setState(() => _draft = _draft.copyWith(discount: value)),
                    ),
                  ),
                  const SizedBox(height: 8),
                  _AmountRow(
                    label: l.t('receipt.fees'),
                    value: l.money(formatDecimal(totals.fees)),
                    onTap: () => _editAmount(
                      title: l.t('receipt.fees'),
                      current: _draft.fees,
                      onSave: (value) => setState(() => _draft = _draft.copyWith(fees: value)),
                    ),
                  ),
                ],
              ),
            ),
            SafeArea(
              top: false,
              child: Container(
                padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
                decoration: const BoxDecoration(
                  border: Border(top: BorderSide(color: Palette.line)),
                ),
                child: Row(
                  children: [
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(l.t('receipt.total'), style: Styles.small),
                        Text(l.money(formatDecimal(totals.total > 0 ? totals.total : 0)), style: Styles.title),
                      ],
                    ),
                    const SizedBox(width: 16),
                    Expanded(
                      child: MainButton(
                        l.t('receipt.save', {'count': totals.groupCount > 0 ? totals.groupCount : 1}),
                        height: 50,
                        onPressed: valid && !_saving ? _save : null,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MetaPill extends StatelessWidget {
  const _MetaPill({required this.icon, required this.label, required this.onTap});

  final LineIcon icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => InkWell(
    borderRadius: BorderRadius.circular(18),
    onTap: onTap,
    child: Container(
      height: 48,
      padding: const EdgeInsets.symmetric(horizontal: 14),
      decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(18)),
      child: Row(
        children: [
          Line(icon, size: 18, color: Palette.brand),
          const SizedBox(width: 8),
          Expanded(
            child: Text(label, style: Styles.body, overflow: TextOverflow.ellipsis),
          ),
          const Line(LineIcon.chevronDown, size: 16, color: Palette.muted),
        ],
      ),
    ),
  );
}

class _MismatchBanner extends StatelessWidget {
  const _MismatchBanner({required this.fix, required this.l, required this.onApply});

  final ReceiptFix fix;
  final L10n l;
  final VoidCallback onApply;

  @override
  Widget build(BuildContext context) {
    final message = fix.diff < 0
        ? l.t('receipt.short', {'amount': l.money(formatDecimal(fix.diff.abs()))})
        : l.t('receipt.over', {'amount': l.money(formatDecimal(fix.diff))});
    final buttonLabel = switch (fix.kind) {
      ReceiptFixKind.removeFees => l.t('receipt.fixFees'),
      ReceiptFixKind.removeDiscount => l.t('receipt.fixDiscount'),
      ReceiptFixKind.addItem => l.t('receipt.fixAdd', {'amount': l.money(formatDecimal(fix.amount))}),
      ReceiptFixKind.reduceDiscount => l.t('receipt.fixReduce', {'amount': l.money(formatDecimal(fix.amount))}),
    };
    return Container(
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
      decoration: BoxDecoration(
        color: Palette.near.withValues(alpha: 0.12),
        border: Border.all(color: Palette.near),
        borderRadius: BorderRadius.circular(18),
      ),
      child: Row(
        children: [
          const Line(LineIcon.circleAlert, size: 18, color: Palette.nearInk),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: Styles.small.copyWith(color: Palette.nearInk, fontWeight: FontWeight.w600),
            ),
          ),
          TextButton(onPressed: onApply, child: Text(buttonLabel)),
        ],
      ),
    );
  }
}

class _LineTile extends StatelessWidget {
  const _LineTile({required this.line, required this.category, required this.l, required this.onTap});

  final ReceiptLine line;
  final Category? category;
  final L10n l;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final uncat = category == null;
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: InkWell(
        borderRadius: BorderRadius.circular(18),
        onTap: onTap,
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
          decoration: BoxDecoration(
            color: uncat ? Palette.near.withValues(alpha: 0.08) : Palette.card,
            border: uncat ? Border.all(color: Palette.near) : null,
            borderRadius: BorderRadius.circular(18),
          ),
          child: Row(
            children: [
              if (category != null)
                Tile(category!.icon, color: category!.color, size: 36)
              else
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(color: Palette.near.withValues(alpha: 0.18), borderRadius: BorderRadius.circular(12)),
                  child: const Center(child: Line(LineIcon.tag, size: 18, color: Palette.nearInk)),
                ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(line.name.isEmpty ? l.t('receipt.itemName') : line.name, style: Styles.body, maxLines: 1, overflow: TextOverflow.ellipsis),
                    Text(category?.name ?? l.t('common.uncategorized'), style: Styles.small),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              Text(l.money(formatDecimal(parseAmount(line.amount))), style: Styles.strong),
            ],
          ),
        ),
      ),
    );
  }
}

class _AmountRow extends StatelessWidget {
  const _AmountRow({required this.label, required this.value, required this.onTap});

  final String label;
  final String value;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => InkWell(
    borderRadius: BorderRadius.circular(18),
    onTap: onTap,
    child: Container(
      height: 50,
      padding: const EdgeInsets.symmetric(horizontal: 16),
      decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(18)),
      child: Row(
        children: [
          Expanded(child: Text(label, style: Styles.body)),
          Text(value, style: Styles.strong),
        ],
      ),
    ),
  );
}

class _ItemResult {
  const _ItemResult({this.line, this.deleted = false});

  final ReceiptLine? line;
  final bool deleted;
}

class _ItemEditor extends ConsumerStatefulWidget {
  const _ItemEditor({required this.initial, required this.categories, required this.canDelete});

  final ReceiptLine initial;
  final List<Category> categories;
  final bool canDelete;

  @override
  ConsumerState<_ItemEditor> createState() => _ItemEditorState();
}

class _ItemEditorState extends ConsumerState<_ItemEditor> {
  late final TextEditingController _name = TextEditingController(text: widget.initial.name);
  late String _amount = widget.initial.amount;
  late String? _categoryId = widget.initial.categoryId;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _pickAmount() async {
    final l = ref.read(l10nProvider);
    final result = await askAmount(
      context,
      title: l.t('common.amount'),
      initial: AmountInput.saved(parseAmount(_amount) > 0 ? _amount : null, l.separators),
    );
    if (result?.amount != null && mounted) setState(() => _amount = result!.amount!);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final valid = _name.text.trim().isNotEmpty && parseAmount(_amount) > 0;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        TextField(
          controller: _name,
          maxLength: 200,
          onChanged: (_) => setState(() {}),
          decoration: InputDecoration(
            labelText: l.t('receipt.itemName'),
            counterText: '',
            filled: true,
            fillColor: Palette.card,
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(18), borderSide: BorderSide.none),
          ),
        ),
        const SizedBox(height: 10),
        _AmountRow(label: l.t('common.amount'), value: l.money(formatDecimal(parseAmount(_amount))), onTap: _pickAmount),
        const SizedBox(height: 12),
        Text(l.t('common.category'), style: Styles.section),
        const SizedBox(height: 8),
        ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 220),
          child: GridView.count(
            shrinkWrap: true,
            crossAxisCount: 4,
            mainAxisSpacing: 8,
            crossAxisSpacing: 8,
            childAspectRatio: 0.9,
            children: [
              GridChoice(
                leading: Container(
                  width: 38,
                  height: 38,
                  decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(12)),
                  child: const Center(child: Line(LineIcon.tag, size: 18, color: Palette.muted)),
                ),
                label: l.t('common.uncategorized'),
                selected: _categoryId == null,
                onTap: () => setState(() => _categoryId = null),
              ),
              for (final cat in widget.categories)
                GridChoice(
                  leading: Tile(cat.icon, color: cat.color, size: 38),
                  label: cat.name,
                  selected: _categoryId == cat.id,
                  onTap: () => setState(() => _categoryId = cat.id),
                ),
            ],
          ),
        ),
        const SizedBox(height: 14),
        ButtonRow(
          children: [
            if (widget.canDelete)
              MainButton(
                l.t('common.delete'),
                kind: ButtonKind.danger,
                height: 48,
                onPressed: () => Navigator.pop(context, const _ItemResult(deleted: true)),
              ),
            MainButton(
              l.t('common.done'),
              height: 48,
              onPressed: valid
                  ? () => Navigator.pop(
                      context,
                      _ItemResult(
                        line: ReceiptLine(name: _name.text.trim(), amount: _amount, categoryId: _categoryId),
                      ),
                    )
                  : null,
            ),
          ],
        ),
      ],
    );
  }
}
