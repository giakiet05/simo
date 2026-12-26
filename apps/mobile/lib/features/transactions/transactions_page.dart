import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import 'filter.dart';
import 'transaction_form.dart';
import 'transaction_rows.dart';

/// Every transaction under its day, month and year, with search, filters and selection.
class TransactionsPage extends ConsumerStatefulWidget {
  /// Creates the list. With an [initial] filter it is a screen of its own instead of a tab.
  const TransactionsPage({this.initial, super.key});

  /// The first filter.
  final TransactionFilter? initial;

  @override
  ConsumerState<TransactionsPage> createState() => _TransactionsPageState();
}

class _TransactionsPageState extends ConsumerState<TransactionsPage> {
  late TransactionFilter _filter = widget.initial ?? const TransactionFilter();
  late bool _searching = widget.initial?.text != null;
  late final _search = TextEditingController(text: widget.initial?.text);
  Timer? _typing;

  /// Ids of the chosen rows, or null when not selecting.
  Set<String>? _selected;

  L10n get _l => ref.read(l10nProvider);
  Changes get _changes => ref.read(changesProvider);

  @override
  void dispose() {
    _typing?.cancel();
    _search.dispose();
    super.dispose();
  }

  void _show(TransactionFilter filter) => setState(() {
    _filter = filter;
    if (_selected != null) _selected = {};
  });

  void _type(String text) {
    _typing?.cancel();
    _typing = Timer(const Duration(milliseconds: 300), () => _show(_filter.withText(text.trim().isEmpty ? null : text.trim())));
  }

  void _closeSearch() {
    _typing?.cancel();
    _search.clear();
    setState(() => _searching = false);
    _show(_filter.withText(null));
  }

  void _toggle(String id) => setState(() {
    final selected = _selected ??= {};
    if (!selected.remove(id)) selected.add(id);
  });

  Future<void> _update(Json set) async {
    final ids = [..._selected!];
    final reply = await _changes.run(
      (api) => api.post('/transactions/bulk-update', {'ids': ids, 'set': set}),
      done: (_) => _l.t('tx.updatedMany', {'count': ids.length}),
    );
    if (reply != null && mounted) setState(() => _selected = null);
  }

  Future<void> _delete() async {
    final ids = [..._selected!];
    final count = {'count': ids.length};
    if (!await askSure(context, title: _l.t('tx.deleteManyAsk', count), yes: _l.t('common.delete'))) return;
    final reply = await _changes.run((api) => api.post('/transactions/bulk-delete', {'ids': ids}), done: (_) => _l.t('tx.deletedMany', count));
    if (reply != null && mounted) setState(() => _selected = null);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final filter = _filter;
    final list = ref.pages(filter.path);
    final items = list.value?.items(Transaction.new) ?? const <Transaction>[];
    final summary = list.value == null ? null : Totals(list.value!.pages.first['summary'] as Json);
    final selected = _selected;
    return PopScope(
      canPop: selected == null && !_searching,
      onPopInvokedWithResult: (didPop, _) {
        if (didPop) return;
        if (selected != null) {
          setState(() => _selected = null);
        } else {
          _closeSearch();
        }
      },
      child: SheetPage(
        titleBar: SizedBox(height: 52, child: Row(children: selected == null ? _titleBar(l, filter) : _selectionBar(l, items))),
        header: !filter.isActive
            ? null
            : Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (filter.count > 0) ...[FilterChips(filter, onChanged: _show), const SizedBox(height: 10)],
                  Row(children: _results(l, filter, summary)),
                ],
              ),
        leave: Leave.none,
        floating: selected == null ? const AddButton() : null,
        bottom: selected == null || selected.isEmpty ? null : _selectionActions(l, items),
        body: _list(l, filter, list, items),
      ),
    );
  }

  /// What the filtered transactions add up to.
  List<Widget> _results(L10n l, TransactionFilter filter, Totals? summary) => [
    // Transfers add up to nothing, so they are counted.
    if (filter.kind == 'transfer')
      Text(l.t('tx.count', {'count': summary?.count ?? 0}), style: Styles.title.copyWith(fontSize: 20))
    else
      for (final (kind, label, amount) in [
        ('expense', 'tx.totalExpense', summary?.expense ?? '0'),
        ('income', 'tx.totalIncome', summary?.income ?? '0'),
      ])
        // A kind without money is left out, unless the filter asks for it.
        if (double.parse(amount) != 0 || kind == (filter.kind ?? 'expense'))
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(l.t(label), style: const TextStyle(fontSize: 13.5)),
                FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Text(l.shortFlow(kind, amount), style: Styles.title.copyWith(fontSize: 20)),
                ),
              ],
            ),
          ),
  ];

  Widget _list(L10n l, TransactionFilter filter, AsyncValue<PageList> list, List<Transaction> items) {
    final rows = list.value == null
        ? const <Widget>[]
        : groupByDay(
            items,
            l: l,
            dayOf: (item) => item.occurredOn,
            totals: periodTotals(list.value!),
            row: (item) => TransactionRow(
              item,
              key: ValueKey(item.id),
              leading: _selected == null ? null : _Check(selected: _selected!.contains(item.id)),
              onTap: _selected == null ? null : () => _toggle(item.id),
              onLongPress: () => _toggle(item.id),
            ),
          );
    final more = list.value?.next != null;
    return ListView.builder(
      key: PageStorageKey(filter.path),
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.fromLTRB(20, 12, 20, 96),
      itemCount: rows.isEmpty ? 2 : rows.length + (more ? 2 : 1),
      itemBuilder: (context, index) {
        if (index == 0) return const OfflineBanner();
        if (rows.isEmpty) return Load(list, heights: const [420], builder: (_) => Empty(l.t(filter.isActive ? 'tx.noneFound' : 'tx.none')));
        return index > rows.length ? LoadMore(filter.path, key: ValueKey(items.length)) : rows[index - 1];
      },
    );
  }

  List<Widget> _titleBar(L10n l, TransactionFilter filter) {
    if (_searching) {
      return [
        Expanded(
          child: HeaderSearch(
            controller: _search,
            hint: l.t('tx.search'),
            autofocus: widget.initial == null,
            onChanged: _type,
            onClose: _closeSearch,
            closeLabel: l.t('common.close'),
          ),
        ),
        _filterButton(l, filter),
      ];
    }
    return [
      if (widget.initial != null)
        Transform.translate(
          offset: const Offset(-12, 0),
          child: IconAction(LineIcon.chevronLeft, label: l.t('common.back'), onPressed: () => Navigator.pop(context)),
        ),
      Expanded(
        child: Text(l.t('nav.transactions'), style: Styles.title.copyWith(fontSize: 19, color: Colors.white)),
      ),
      IconAction(LineIcon.listChecks, label: l.t('common.select'), onPressed: () => setState(() => _selected = {})),
      IconAction(LineIcon.search, label: l.t('tx.search'), onPressed: () => setState(() => _searching = true)),
      _filterButton(l, filter),
    ];
  }

  Widget _filterButton(L10n l, TransactionFilter filter) => Badge(
    isLabelVisible: filter.count > 0,
    label: Text('${filter.count}'),
    backgroundColor: Palette.yellow,
    textColor: Palette.ink,
    offset: const Offset(-4, 2),
    child: IconAction(
      LineIcon.listFilter,
      label: l.t('tx.filter'),
      onPressed: () async {
        final next = await openPage<Object?>(context, FilterPage(filter));
        if (next is TransactionFilter && mounted) _show(next);
      },
    ),
  );

  List<Widget> _selectionBar(L10n l, List<Transaction> items) {
    return [
      Transform.translate(
        offset: const Offset(-12, 0),
        child: IconAction(LineIcon.x, label: l.t('tx.unselect'), onPressed: () => setState(() => _selected = null)),
      ),
      Expanded(
        child: Text(l.t('tx.selected', {'count': _selected!.length}), style: Styles.title.copyWith(color: Colors.white)),
      ),
      TextButton(
        onPressed: () => setState(() => _selected = _selected!.length == items.length ? {} : {for (final item in items) item.id}),
        style: TextButton.styleFrom(foregroundColor: Colors.white, minimumSize: const Size(44, 44)),
        child: Text(l.t('tx.selectAll')),
      ),
    ];
  }

  Widget _selectionActions(L10n l, List<Transaction> items) {
    final kinds = {
      for (final item in items)
        if (_selected!.contains(item.id)) item.kind,
    };
    return ButtonRow(
      children: [
        // Only categories that fit every selected transaction can be applied, and a transfer
        // has none.
        if (kinds.length == 1 && !kinds.contains('transfer'))
          MainButton(
            l.t('common.category'),
            kind: ButtonKind.soft,
            height: 48,
            onPressed: () async {
              final picked = await pickCategory(context, ref, kind: kinds.single, value: null);
              if (picked != null) await _update({'category_id': picked.value});
            },
          ),
        // A transfer has two wallets, so there is no single one to change.
        if (!kinds.contains('transfer'))
          MainButton(
            l.t('common.wallet'),
            kind: ButtonKind.soft,
            height: 48,
            onPressed: () async {
              final picked = await pickWallet(context, ref, value: null);
              if (picked?.value case final id?) await _update({'wallet_id': id});
            },
          ),
        MainButton(
          l.t('common.date'),
          kind: ButtonKind.soft,
          height: 48,
          onPressed: () async {
            final day = await pickDay(context, value: l.today);
            if (day != null) await _update({'occurred_on': day});
          },
        ),
        MainButton(l.t('common.delete'), kind: ButtonKind.danger, height: 48, onPressed: _delete),
      ],
    );
  }
}

class _Check extends StatelessWidget {
  const _Check({required this.selected});

  final bool selected;

  @override
  Widget build(BuildContext context) => Semantics(
    checked: selected,
    child: Container(
      width: 40,
      height: 40,
      alignment: Alignment.center,
      child: Container(
        width: 26,
        height: 26,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          shape: BoxShape.circle,
          color: selected ? Palette.brand : Colors.transparent,
          border: Border.all(width: 2, color: selected ? Palette.brand : Palette.switchOff),
        ),
        child: selected ? const Line(LineIcon.check, size: 16, color: Colors.white, width: 3) : null,
      ),
    ),
  );
}
