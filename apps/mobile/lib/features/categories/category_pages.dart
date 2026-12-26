import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/formula.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/form.dart';
import '../../ui/keypad.dart';
import '../../ui/layout.dart';
import '../../ui/limit.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../transactions/filter.dart';
import '../transactions/transaction_form.dart';
import '../transactions/transaction_rows.dart';
import '../wallets/wallets_page.dart';

/// One category in a month with its transactions.
class CategoryPage extends ConsumerStatefulWidget {
  /// Creates the screen. Without a [month] it shows the current one.
  const CategoryPage(this.id, {this.month, this.kind = 'expense', super.key});

  /// Id of the category, or [uncategorizedId], which can be looked at but not edited.
  final String id;

  /// The first month shown.
  final String? month;

  /// Kind of the entries under [uncategorizedId]; a real category knows its own.
  final String kind;

  @override
  ConsumerState<CategoryPage> createState() => _CategoryPageState();
}

class _CategoryPageState extends ConsumerState<CategoryPage> {
  late String _month = widget.month ?? monthOf(ref.read(l10nProvider).today);
  String? _walletId;

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final hidden = widget.id == uncategorizedId;
    final category = hidden ? null : ref.categories(_month).value?.where((category) => category.id == widget.id).firstOrNull;
    // Both kinds share the hidden category, so its figures come from the statistics of one.
    final total = hidden
        ? ref.categoryStats(_month, widget.kind).value?.where((item) => item.categoryId == null).firstOrNull?.total
        : category?.total;
    final kind = category?.kind ?? widget.kind;
    final path = TransactionFilter(month: _month, kind: hidden ? kind : null, categoryId: widget.id, walletId: _walletId).path;
    final limit = category?.limit;
    return SheetPage(
      // Until the category is loaded its kind is unknown.
      floating: hidden || category != null ? AddButton(walletId: _walletId, kind: kind, categoryId: category?.id) : null,
      title: hidden ? l.t('common.uncategorized') : category?.name ?? '',
      actions: [
        if (category != null)
          IconAction(
            LineIcon.pencil,
            label: l.t('category.edit'),
            onPressed: () => openPage<void>(context, CategoryForm(category: category)),
          ),
      ],
      header: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          MonthStepper(value: _month, color: Colors.white, onChanged: (month) => setState(() => _month = month)),
          HeaderFigure(l.t(kind == 'income' ? 'category.earnedIn' : 'category.spentIn', {'month': l.monthInline(_month)}), l.flow(kind, total ?? 0)),
          if (category != null && limit != null) ...[
            const SizedBox(height: 10),
            LimitUse(total: double.parse(category.total), limit: double.parse(limit), onHeader: true),
          ],
        ],
      ),
      children: [
        if (ref.watch(walletsNowProvider).length > 1)
          SizedBox(
            height: 46,
            child: ListView(
              scrollDirection: Axis.horizontal,
              children: [
                for (final (id, name) in [(null, l.t('common.all')), for (final wallet in ref.watch(walletsNowProvider)) (wallet.id, wallet.name)])
                  Padding(
                    padding: const EdgeInsets.only(right: 8),
                    child: IntrinsicWidth(
                      child: ChoiceChipBox(
                        selected: id == _walletId,
                        onTap: () => setState(() => _walletId = id),
                        child: Padding(padding: const EdgeInsets.symmetric(horizontal: 12), child: Text(name)),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        Load(
          ref.pages(path),
          heights: const [320],
          builder: (list) {
            final items = list.items(Transaction.new);
            if (items.isEmpty) return Empty(l.t('tx.none'));
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ...groupByDay(items, l: l, dayOf: (item) => item.occurredOn, row: TransactionRow.new),
                if (list.next != null) LoadMoreButton(path),
              ],
            );
          },
        ),
      ],
    );
  }
}

/// Adds or edits a category. A limit always applies from the current month on.
class CategoryForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const CategoryForm({this.category, this.kind = 'expense', super.key});

  /// The category to edit, or null for a new one.
  final Category? category;

  /// Kind of a new category.
  final String kind;

  @override
  ConsumerState<CategoryForm> createState() => _CategoryFormState();
}

class _CategoryFormState extends FormState<CategoryForm> {
  Category? get _saved => widget.category;

  late String _kind = _saved?.kind ?? widget.kind;
  late final TextEditingController _name = field(_saved?.name);
  late Look _look = _saved == null ? (icon: 'gift', color: '#D22F74') : (icon: _saved!.icon, color: _saved!.color);
  late AmountInput _limit;

  @override
  void prepare() => _limit = AmountInput.saved(_saved?.limit, l.separators);

  @override
  String get snapshot => [_name.text, _look, _limit.text].join('|');

  Future<void> _save() async {
    if (!checkName(_name)) return;
    final body = {
      'name': _name.text.trim(),
      'icon': _look.icon,
      'color': _look.color,
      if (_kind == 'expense') 'limit': _limit.isPositive ? _limit.amount : null,
    };
    final reply = await changes.run(
      (api) => _saved == null ? api.post('/categories', {'id': id, 'kind': _kind, ...body}) : api.patch('/categories/${_saved!.id}', body),
      done: (_) => l.t('category.saved'),
    );
    if (reply != null) close();
  }

  Future<void> _delete() async {
    final sure = await askSure(
      context,
      title: l.t('category.deleteAsk', {'name': _saved!.name}),
      text: l.t('category.deleteText'),
      yes: l.t('common.delete'),
    );
    if (!sure) return;
    final reply = await changes.run((api) => api.delete('/categories/${_saved!.id}'), done: (_) => l.t('category.deleted'));
    if (reply != null && mounted) Navigator.of(context).popUntil((route) => route.isFirst);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return guard(
      SheetPage(
        title: l.t(_saved == null ? 'category.add' : 'category.edit'),
        leave: Leave.close,
        tight: true,
        actions: [if (_saved != null) DeleteAction(label: l.t('common.delete'), onPressed: _delete)],
        bottom: MainButton(l.t('common.save'), onPressed: _save),
        children: [
          if (_saved == null) ...[
            Segmented(options: kindOptions(l), value: _kind, onChanged: (kind) => setState(() => _kind = kind)),
            const SizedBox(height: 10),
          ],
          NameBox(look: _look, label: l.t('common.name'), controller: _name, hint: l.t('category.namePlaceholder')),
          const SizedBox(height: 10),
          if (_kind == 'expense') ...[
            AmountBox(
              label: l.t('category.limit'),
              empty: l.t('category.noLimit'),
              input: _limit,
              l: l,
              onChanged: (limit) => setState(() => _limit = limit),
            ),
            const SizedBox(height: 10),
          ],
          LookFields(form: 'category', value: _look, onChanged: (look) => setState(() => _look = look)),
        ],
      ),
    );
  }
}
