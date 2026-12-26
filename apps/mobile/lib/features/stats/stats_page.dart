import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/charts.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/pickers.dart';
import '../../ui/theme.dart';
import '../categories/category_pages.dart';
import '../shell/tabs.dart';
import '../transactions/transaction_form.dart';

/// Cash flow over time, and totals by category for one month.
class StatsPage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const StatsPage({super.key});

  @override
  ConsumerState<StatsPage> createState() => _StatsPageState();
}

class _StatsPageState extends ConsumerState<StatsPage> {
  String _kind = 'expense';
  String? _month;

  /// The category that is highlighted in the ring and shows more in the list.
  String? _open;

  /// Height of everything on the cash flow screen besides the chart.
  static const _aroundChart = 146.0;

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final view = ref.watch(tabProvider).stats;
    final month = _month ?? monthOf(l.today);
    return SheetPage(
      title: l.t('nav.stats'),
      leave: Leave.none,
      header: Segmented(
        onHeader: true,
        options: [(StatsView.flow, l.t('stats.flow')), (StatsView.categories, l.t('stats.categories'))],
        value: view,
        onChanged: ref.read(tabProvider.notifier).showStats,
      ),
      body: view == StatsView.flow
          ? LayoutBuilder(builder: (context, box) => _scroll(view, _flow(l, month, box.maxHeight)))
          : _scroll(view, _categories(l, month)),
    );
  }

  Widget _scroll(StatsView view, List<Widget> children) =>
      ListView(key: PageStorageKey(view), padding: const EdgeInsets.fromLTRB(20, 18, 20, 24), children: [const OfflineBanner(), ...children]);

  void _pick(String month) => setState(() => _month = month);

  /// The cash flow chart, as tall as the [room] on the screen allows.
  List<Widget> _flow(L10n l, String month, double room) => [
    Load(
      ref.cashFlow,
      heights: const [460],
      builder: (months) {
        final selected = months.where((item) => item.month == month).firstOrNull ?? months.lastOrNull;
        if (selected == null) return Empty(l.t('stats.none'));
        return CardBox(
          padding: const EdgeInsets.all(16),
          children: [
            Text(l.month(selected.month), style: Styles.heading),
            const SizedBox(height: 6),
            Row(
              children: [
                _Figure(l.t('common.income'), l.shortFlow('income', selected.income), const Size(10, 10), Palette.income, colored: true),
                _Figure(l.t('common.expense'), l.shortFlow('expense', selected.expense), const Size(10, 10), Palette.expense, colored: true),
                _Figure(l.t('common.cashFlow'), l.short(selected.net), const Size(14, 2), Palette.ink, negative: double.parse(selected.net) < 0),
              ],
            ),
            const SizedBox(height: 10),
            FlowChart(months: months, selected: selected.month, onPick: _pick, height: max(330, room - _aroundChart)),
          ],
        );
      },
    ),
  ];

  List<Widget> _categories(L10n l, String month) {
    final flow = ref.cashFlow.value;
    final first = flow?.firstOrNull?.month;
    final now = monthOf(l.today);
    // The months next to this one load early, so a swipe shows them at once.
    if (first == null || month.compareTo(first) > 0) ref.categoryStats(addMonths(month, -1), _kind);
    if (month.compareTo(now) < 0) ref.categoryStats(addMonths(month, 1), _kind);
    final list = ref.categoryStats(month, _kind);
    int between(String from, String to) =>
        (int.parse(to.substring(0, 4)) - int.parse(from.substring(0, 4))) * 12 + int.parse(to.substring(5)) - int.parse(from.substring(5));
    void show(String next) => setState(() {
      _month = next;
      _open = null;
    });
    return [
      Segmented(
        options: kindOptions(l),
        value: _kind,
        onChanged: (kind) => setState(() {
          _kind = kind;
          _open = null;
        }),
      ),
      const SizedBox(height: 6),
      MonthStepper(value: month, onChanged: show, first: first, centered: true),
      const SizedBox(height: 6),
      MonthSwipe(
        months: first == null ? 1 : between(first, now) + 1,
        back: max(0, between(month, now)),
        onSwipe: (step) => show(addMonths(month, step)),
        builder: (dots) => Load(
          list,
          heights: const [300],
          builder: (items) => CardBox(
            padding: const EdgeInsets.fromLTRB(16, 18, 16, 16),
            children: [
              if (items.every((item) => double.parse(item.total) == 0))
                Empty(l.t('stats.none'))
              else
                CategoryRing(
                  items: [
                    for (final item in items)
                      (
                        key: item.categoryId ?? uncategorizedId,
                        name: item.name ?? l.t('common.uncategorized'),
                        color: item.color,
                        total: double.parse(item.total),
                      ),
                  ],
                  kind: _kind,
                  picked: _open,
                  onPick: (key) => setState(() => _open = key),
                ),
              ?dots,
            ],
          ),
        ),
      ),
      const SizedBox(height: 14),
      if (list.value case final items? when items.isNotEmpty)
        CardBox(
          children: [
            CategoryBars(
              [for (final item in items) barOf(item)],
              onPick: (id) => setState(() => _open = _open == id ? null : id),
              below: (bar) => bar.id != _open ? null : _detail(l, items.firstWhere((item) => (item.categoryId ?? uncategorizedId) == bar.id), month),
            ),
          ],
        ),
    ];
  }

  /// More about the tapped category.
  Widget _detail(L10n l, CategoryTotal item, String month) {
    final id = item.categoryId ?? uncategorizedId;
    Widget button(String label, VoidCallback onPressed, {bool filled = false}) => TextButton(
      onPressed: onPressed,
      style: TextButton.styleFrom(
        backgroundColor: filled ? Palette.soft : null,
        minimumSize: const Size(44, 44),
        padding: const EdgeInsets.symmetric(horizontal: 10),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      ),
      child: Text(label),
    );
    return Padding(
      padding: const EdgeInsets.only(top: 6),
      child: Row(
        children: [
          Expanded(
            child: FittedBox(
              fit: BoxFit.scaleDown,
              alignment: Alignment.centerLeft,
              child: Text(l.t(_kind == 'expense' ? 'stats.share' : 'stats.shareIncome', {'percent': item.share.round()}), style: Styles.label),
            ),
          ),
          if (item.categoryId != null)
            button(l.t('common.edit'), () {
              // The form needs the whole category, and limits always change from this month on.
              final category = ref.read(categoriesNowProvider(_kind)).where((category) => category.id == id).firstOrNull;
              if (category != null) openPage<void>(context, CategoryForm(category: category));
            }),
          button(l.t('common.view'), filled: true, () => openPage<void>(context, CategoryPage(id, month: month, kind: _kind))),
        ],
      ),
    );
  }
}

class _Figure extends StatelessWidget {
  const _Figure(this.label, this.value, this.mark, this.color, {this.colored = false, this.negative = false});

  final String label;
  final String value;
  final Size mark;
  final Color color;

  /// Whether the value wears the color of its mark.
  final bool colored;

  /// Whether the value is below zero, which is red.
  final bool negative;

  @override
  Widget build(BuildContext context) => Expanded(
    child: Padding(
      padding: const EdgeInsets.only(right: 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: mark.width,
                height: mark.height,
                decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(mark.height > 4 ? 3 : 0)),
              ),
              const SizedBox(width: 6),
              Flexible(
                child: Text(label, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.small),
              ),
            ],
          ),
          FittedBox(
            fit: BoxFit.scaleDown,
            child: Text(value, style: Styles.section.copyWith(color: colored ? color : (negative ? Palette.expense : null))),
          ),
        ],
      ),
    ),
  );
}
