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
import '../../ui/toast.dart';

/// How many quick entries fit on the first screen.
const maxPins = 5;

/// The entries of the first screen in one row.
class QuickGrid extends ConsumerWidget {
  /// Creates the row.
  const QuickGrid(this.entries, {required this.onTap, this.hidden = false, super.key});

  /// The entries in their order.
  final List<QuickEntry> entries;

  /// Called with a tapped entry, or null when they cannot be tapped now.
  final ValueChanged<QuickEntry>? onTap;

  /// Whether amounts are masked.
  final bool hidden;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return TileGrid(
      columns: maxPins,
      gap: 0,
      children: [
        for (final entry in entries.take(maxPins))
          GridChoice(
            leading: Tile(entry.categoryIcon, color: entry.categoryColor, size: 44),
            label: entry.name,
            detail: hidden ? '•••' : l.brief(entry.amount),
            onTap: onTap == null ? null : () => onTap!(entry),
          ),
      ],
    );
  }
}

/// The entries that are on the first screen, in their order.
List<QuickEntry> pinnedEntries(List<QuickEntry> items) =>
    [...items.where((entry) => entry.pinPosition != null)]..sort((a, b) => a.pinPosition!.compareTo(b.pinPosition!));

/// Every quick entry and which ones the first screen shows.
class QuickEntriesPage extends ConsumerWidget {
  /// Creates the screen.
  const QuickEntriesPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    void open([QuickEntry? entry]) => openPage<void>(context, QuickEntryForm(entry: entry));
    Future<void> pin(Iterable<QuickEntry> entries) => ref
        .read(changesProvider)
        .run(
          (api) => api.put('/quick-entries/pins', {
            'ids': [for (final entry in entries) entry.id],
          }),
        );
    return SheetPage(
      title: l.t('settings.quick'),
      actions: [IconAction(LineIcon.plus, label: l.t('settings.quickAdd'), onPressed: open)],
      children: [
        Load(
          ref.quickEntries,
          heights: const [190, 120],
          builder: (items) {
            if (items.isEmpty) {
              return Empty(
                l.t('common.empty'),
                child: MainButton(l.t('settings.quickAdd'), icon: LineIcon.plus, onPressed: open),
              );
            }
            final pinned = pinnedEntries(items);
            final wallets = ref.watch(walletsNowProvider);
            final others = items.where((entry) => entry.pinPosition == null);
            Widget? walletIcon(QuickEntry entry) => switch (wallets.where((wallet) => wallet.id == entry.walletId).firstOrNull) {
              final wallet? => Glyph(wallet.icon, color: wallet.color, size: 14),
              null => null,
            };
            Widget row(QuickEntry entry, Widget button) => ListRow(
              leading: Tile(entry.categoryIcon, color: entry.categoryColor),
              title: entry.name,
              detail: entry.walletName ?? '',
              detailIcon: walletIcon(entry),
              amount: l.money(entry.amount),
              trailing: button,
              onTap: () => open(entry),
            );
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                SectionTitle(l.t('settings.quickOn'), trailing: Text('${pinned.length}/$maxPins', style: Styles.label)),
                if (pinned.isEmpty)
                  Empty(l.t('common.empty'))
                else
                  CardBox(
                    children: [
                      for (final entry in pinned)
                        row(
                          entry,
                          IconAction(
                            LineIcon.x,
                            label: l.t('settings.quickUnpin', {'name': entry.name}),
                            size: 18,
                            color: Palette.muted,
                            onPressed: () => pin(pinned.where((item) => item.id != entry.id)),
                          ),
                        ),
                    ],
                  ),
                if (others.isNotEmpty) ...[
                  const SizedBox(height: 14),
                  SectionTitle(l.t('settings.quickOther')),
                  CardBox(
                    children: [
                      for (final entry in others)
                        row(
                          entry,
                          IconAction(
                            LineIcon.plus,
                            label: l.t('settings.quickPin', {'name': entry.name}),
                            size: 20,
                            color: pinned.length < maxPins ? Palette.brand : Palette.bar,
                            onPressed: () =>
                                pinned.length < maxPins ? pin([...pinned, entry]) : ref.read(toastProvider.notifier).error(l.t('settings.quickFull')),
                          ),
                        ),
                    ],
                  ),
                ],
              ],
            );
          },
        ),
      ],
    );
  }
}

/// Adds or edits a quick entry.
class QuickEntryForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const QuickEntryForm({this.entry, super.key});

  /// The entry to edit, or null for a new one.
  final QuickEntry? entry;

  @override
  ConsumerState<QuickEntryForm> createState() => _QuickEntryFormState();
}

class _QuickEntryFormState extends FormState<QuickEntryForm> {
  QuickEntry? get _saved => widget.entry;

  late final TextEditingController _name = field(_saved?.name);
  late AmountInput _amount;
  late String? _categoryId = _saved?.categoryId;
  late String? _walletId = _saved?.walletId ?? defaultWallet(ref.read(walletsNowProvider))?.id;

  @override
  void prepare() => _amount = AmountInput.saved(_saved?.amount, l.separators);

  @override
  String get snapshot => [_name.text, _amount.text, _categoryId, _walletId].join('|');

  Future<void> _save() async {
    if (!checkAmount(_amount) || !checkName(_name)) return;
    final body = {'name': _name.text.trim(), 'amount': _amount.amount, 'category_id': _categoryId, 'wallet_id': _walletId};
    final reply = await changes.run(
      (api) => _saved == null ? api.post('/quick-entries', {'id': id, ...body}) : api.patch('/quick-entries/${_saved!.id}', body),
      done: (_) => l.t('settings.quickSaved'),
    );
    if (reply != null) close();
  }

  Future<void> _delete() async {
    final reply = await changes.run((api) => api.delete('/quick-entries/${_saved!.id}'), done: (_) => l.t('settings.quickDeleted'));
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final category = ref.watch(categoriesNowProvider('expense')).where((category) => category.id == _categoryId).firstOrNull;
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == _walletId).firstOrNull;
    return guard(
      SheetPage(
        title: l.t(_saved == null ? 'settings.quickAdd' : 'settings.quickEdit'),
        leave: Leave.close,
        actions: [if (_saved != null) DeleteAction(label: l.t('common.delete'), onPressed: _delete)],
        header: AmountHeader(label: l.t('common.amount'), input: _amount, l: l, onChanged: (amount) => setState(() => _amount = amount)),
        bottom: MainButton(l.t('common.save'), onPressed: _save),
        children: [
          TextBox(label: l.t('common.name'), controller: _name, maxLength: 60),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(
                l.t('common.category'),
                leading: Tile(category?.icon, color: category?.color, size: 32),
                value: category?.name ?? l.t('common.uncategorized'),
                onTap: () async {
                  final picked = await pickCategory(context, ref, kind: 'expense', value: _categoryId);
                  if (picked != null) setState(() => _categoryId = picked.value);
                },
              ),
              FieldRow(
                l.t('common.wallet'),
                leading: Tile(wallet?.icon ?? 'wallet', color: wallet?.color ?? '#5F6C78', size: 32),
                value: wallet?.name ?? '',
                onTap: () async {
                  final picked = await pickWallet(context, ref, value: _walletId);
                  if (picked != null) setState(() => _walletId = picked.value);
                },
              ),
            ],
          ),
        ],
      ),
    );
  }
}
