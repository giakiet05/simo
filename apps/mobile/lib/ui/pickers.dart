import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/data.dart';
import '../core/days.dart';
import 'controls.dart';
import 'glyph.dart';
import 'line_icon.dart';
import 'sheet.dart';
import 'theme.dart';

/// A chosen value. Wrapping it tells "none" from "closed without choosing".
typedef Picked<T> = ({T value});

/// Asks for one of several values.
Future<Picked<T>?> pickOption<T>(
  BuildContext context, {
  required String title,
  required T value,
  required List<({T value, String label, String? detail, Widget? leading})> options,
}) => showSheet(
  context,
  title: title,
  builder: (context) => Column(
    children: [
      for (final option in options)
        Semantics(
          selected: option.value == value,
          child: InkWell(
            onTap: () => Navigator.pop(context, (value: option.value)),
            borderRadius: BorderRadius.circular(16),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 60),
              child: Row(
                children: [
                  if (option.leading case final leading?) ...[leading, const SizedBox(width: 14)],
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(option.label, style: Styles.body),
                        if (option.detail case final detail?) Text(detail, style: Styles.small),
                      ],
                    ),
                  ),
                  if (option.value == value) const Line(LineIcon.check, color: Palette.brand, width: 2.4),
                ],
              ),
            ),
          ),
        ),
    ],
  ),
);

/// Asks for a wallet. [empty] is the text of the choice without a wallet.
Future<Picked<String?>?> pickWallet(BuildContext context, WidgetRef ref, {required String? value, String? empty, String? title}) {
  final l = ref.read(l10nProvider);
  return pickOption<String?>(
    context,
    title: title ?? l.t('common.wallet'),
    value: value,
    options: [
      if (empty != null) (value: null, label: empty, detail: null, leading: const Tile('wallet', color: '#5F6C78')),
      for (final wallet in ref.read(walletsNowProvider))
        (value: wallet.id, label: wallet.name, detail: l.money(wallet.balance), leading: Tile(wallet.icon, color: wallet.color)),
    ],
  );
}

/// Asks for a category of one kind.
Future<Picked<String?>?> pickCategory(BuildContext context, WidgetRef ref, {required String kind, required String? value}) {
  final l = ref.read(l10nProvider);
  return showSheet(
    context,
    title: l.t('common.category'),
    builder: (context) => TileGrid(
      children: [
        for (final category in ref.read(categoriesNowProvider(kind)))
          GridChoice(
            leading: Tile(category.icon, color: category.color, size: 46),
            label: category.name,
            selected: category.id == value,
            onTap: () => Navigator.pop(context, (value: category.id)),
          ),
        GridChoice(
          leading: const Tile('tag', color: '#5F6C78', size: 46),
          label: l.t('common.uncategorized'),
          selected: value == null,
          onTap: () => Navigator.pop(context, (value: null)),
        ),
      ],
    ),
  );
}

/// Four equal columns.
class TileGrid extends StatelessWidget {
  /// Creates the grid.
  const TileGrid({required this.children, this.columns = 4, this.gap = 8, super.key});

  /// The cells.
  final List<Widget> children;

  /// Cells per row.
  final int columns;

  /// Space between cells.
  final double gap;

  @override
  Widget build(BuildContext context) => Column(
    children: [
      for (var start = 0; start < children.length; start += columns) ...[
        if (start > 0) SizedBox(height: gap),
        IntrinsicHeight(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (var column = 0; column < columns; column++) ...[
                if (column > 0) SizedBox(width: gap),
                Expanded(child: children.elementAtOrNull(start + column) ?? const SizedBox.shrink()),
              ],
            ],
          ),
        ),
      ],
    ],
  );
}

/// An icon above its name.
class GridChoice extends StatelessWidget {
  /// Creates the cell. [filled] gives it a pale background.
  const GridChoice({
    required this.leading,
    required this.label,
    required this.onTap,
    this.detail,
    this.selected = false,
    this.filled = false,
    super.key,
  });

  /// The icon.
  final Widget leading;

  /// The name.
  final String label;

  /// Second line.
  final String? detail;

  /// Whether it is chosen.
  final bool selected;

  /// Whether it has a background while not chosen.
  final bool filled;

  /// Called when tapped, or null when it cannot be tapped now.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    selected: selected,
    child: Material(
      color: selected ? Palette.soft : (filled ? Palette.card : Colors.transparent),
      borderRadius: BorderRadius.circular(18),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 3, vertical: 7),
          child: Column(
            children: [
              leading,
              const SizedBox(height: 5),
              Text(
                label,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: TextStyle(fontSize: 12.5, fontWeight: selected || detail != null ? FontWeight.w600 : FontWeight.w500),
              ),
              if (detail case final detail?) Text(detail, style: Styles.small),
            ],
          ),
        ),
      ),
    ),
  );
}

/// Asks for a day.
Future<String?> pickDay(BuildContext context, {required String value, String? first}) async {
  final from = toDate(first ?? '2000-01-01');
  final initial = toDate(value);
  final picked = await showDatePicker(
    context: context,
    initialDate: initial.isBefore(from) ? from : initial,
    firstDate: from,
    lastDate: DateTime.utc(2100, 12, 31),
  );
  return picked == null ? null : toDay(DateTime.utc(picked.year, picked.month, picked.day));
}

/// Asks for a month up to the current one.
Future<String?> pickMonth(BuildContext context, WidgetRef ref, String value) =>
    showSheet(context, title: ref.read(l10nProvider).t('freq.month'), builder: (context) => _MonthGrid(value));

class _MonthGrid extends ConsumerStatefulWidget {
  const _MonthGrid(this.value);

  final String value;

  @override
  ConsumerState<_MonthGrid> createState() => _MonthGridState();
}

class _MonthGridState extends ConsumerState<_MonthGrid> {
  late int _year = int.parse(widget.value.substring(0, 4));

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final now = monthOf(l.today);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            IconAction(LineIcon.chevronLeft, label: '${_year - 1}', color: Palette.ink, onPressed: () => setState(() => _year--)),
            Text('$_year', style: Styles.heading),
            IconAction(
              LineIcon.chevronRight,
              label: '${_year + 1}',
              color: Palette.ink,
              onPressed: _year < int.parse(now.substring(0, 4)) ? () => setState(() => _year++) : null,
            ),
          ],
        ),
        const SizedBox(height: 6),
        TileGrid(
          children: [
            for (final month in [for (var index = 1; index <= 12; index++) '$_year-${'$index'.padLeft(2, '0')}'])
              Opacity(
                opacity: month.compareTo(now) > 0 ? 0.4 : 1,
                child: IgnorePointer(
                  ignoring: month.compareTo(now) > 0,
                  child: ChoiceChipBox(selected: month == widget.value, onTap: () => Navigator.pop(context, month), child: Text(l.monthTick(month))),
                ),
              ),
          ],
        ),
        const SizedBox(height: 14),
        MainButton(l.t('tx.thisMonth'), kind: ButtonKind.soft, onPressed: () => Navigator.pop(context, now)),
      ],
    );
  }
}

/// A month between two arrows. Tapping the name opens the list of months.
class MonthStepper extends ConsumerWidget {
  /// Creates the stepper.
  const MonthStepper({required this.value, required this.onChanged, this.first, this.color = Palette.ink, this.centered = false, super.key});

  /// The month.
  final String value;

  /// Called with another month.
  final ValueChanged<String> onChanged;

  /// The earliest month, or null when there is no limit.
  final String? first;

  /// Color of the text and arrows.
  final Color color;

  /// Stands in the middle instead of lining up with the left edge.
  final bool centered;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Row(
      mainAxisSize: centered ? MainAxisSize.max : MainAxisSize.min,
      mainAxisAlignment: centered ? MainAxisAlignment.center : MainAxisAlignment.start,
      children: [
        Transform.translate(
          offset: Offset(centered ? 0 : -12, 0),
          child: IconAction(
            LineIcon.chevronLeft,
            label: l.t('common.previousMonth'),
            color: color,
            onPressed: first != null && value.compareTo(first!) <= 0 ? null : () => onChanged(addMonths(value, -1)),
          ),
        ),
        Transform.translate(
          offset: Offset(centered ? 0 : -8, 0),
          child: MonthButton(value: value, onChanged: onChanged, color: color, arrow: false),
        ),
        Transform.translate(
          offset: Offset(centered ? 0 : -6, 0),
          child: IconAction(
            LineIcon.chevronRight,
            label: l.t('common.nextMonth'),
            color: color,
            onPressed: value.compareTo(monthOf(l.today)) < 0 ? () => onChanged(addMonths(value, 1)) : null,
          ),
        ),
      ],
    );
  }
}

/// A month name that opens the list of months.
class MonthButton extends ConsumerWidget {
  /// Creates the button.
  const MonthButton({required this.value, required this.onChanged, this.color = Colors.white, this.arrow = true, super.key});

  /// The month.
  final String value;

  /// Called with another month.
  final ValueChanged<String> onChanged;

  /// Color of the text.
  final Color color;

  /// Whether an arrow shows that it opens.
  final bool arrow;

  @override
  Widget build(BuildContext context, WidgetRef ref) => Semantics(
    button: true,
    child: InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: () async {
        final month = await pickMonth(context, ref, value);
        if (month != null) onChanged(month);
      },
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 44),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(ref.watch(l10nProvider).month(value), style: Styles.strong.copyWith(color: color)),
            if (arrow) ...[const SizedBox(width: 6), Line(LineIcon.chevronDown, size: 16, color: color)],
          ],
        ),
      ),
    ),
  );
}

/// Icon and color of a wallet, category or goal.
typedef Look = ({String icon, String color});

/// The name of a wallet, category or goal next to a preview of its look.
class NameBox extends StatelessWidget {
  /// Creates the field.
  const NameBox({required this.look, required this.label, required this.controller, required this.hint, super.key});

  /// The look.
  final Look look;

  /// What is named.
  final String label;

  /// Holds the name.
  final TextEditingController controller;

  /// Example shown while empty.
  final String hint;

  @override
  Widget build(BuildContext context) => Row(
    crossAxisAlignment: CrossAxisAlignment.end,
    children: [
      Tile(look.icon, color: look.color, size: 46),
      const SizedBox(width: 10),
      Expanded(
        child: TextBox(label: label, controller: controller, hint: hint, maxLength: 60),
      ),
    ],
  );
}

/// Every color and icon a wallet, category or goal can have.
class LookFields extends ConsumerWidget {
  /// Creates the fields. [form] is 'category', 'wallet' or 'goal', which offer different icons.
  const LookFields({required this.form, required this.value, required this.onChanged, super.key});

  /// Which icons are offered.
  final String form;

  /// The look.
  final Look value;

  /// Called with a new look.
  final ValueChanged<Look> onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final set = IconSet.current;
    // An older record may have a color that is no longer offered. It keeps it until another is picked.
    final current = value.color.toUpperCase();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(l.t('look.color'), style: Styles.section),
        const SizedBox(height: 4),
        TileGrid(
          columns: 9,
          gap: 0,
          children: [
            for (final color in set.palette)
              _Dot(color, selected: color.toUpperCase() == current, onTap: () => onChanged((icon: value.icon, color: color))),
          ],
        ),
        const SizedBox(height: 8),
        Text(l.t('common.icon'), style: Styles.section),
        const SizedBox(height: 6),
        TileGrid(
          columns: 6,
          gap: 6,
          children: [
            for (final icon in set.pickers[form]!)
              _IconChoice(icon, color: value.color, selected: icon == value.icon, onTap: () => onChanged((icon: icon, color: value.color))),
          ],
        ),
      ],
    );
  }
}

class _Dot extends StatelessWidget {
  const _Dot(this.color, {required this.selected, required this.onTap});

  final String color;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final fill = parseColor(color);
    return Semantics(
      button: true,
      selected: selected,
      label: color,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: SizedBox(
          height: 36,
          child: Center(
            child: Container(
              width: selected ? 34 : 28,
              height: selected ? 34 : 28,
              padding: EdgeInsets.all(selected ? 3 : 0),
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                border: selected ? Border.all(width: 2.5, color: fill) : null,
              ),
              child: DecoratedBox(
                decoration: BoxDecoration(shape: BoxShape.circle, color: fill),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _IconChoice extends StatelessWidget {
  const _IconChoice(this.icon, {required this.color, required this.selected, required this.onTap});

  final String icon;
  final String color;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final fill = parseColor(color);
    return Semantics(
      button: true,
      selected: selected,
      label: icon,
      child: GestureDetector(
        onTap: onTap,
        child: Container(
          height: 38,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            color: selected ? tint(fill, 0.15) : Palette.card,
            borderRadius: BorderRadius.circular(13),
            border: Border.all(width: 2, color: selected ? fill : Colors.transparent),
          ),
          child: Glyph(icon, color: selected ? color : '#5F6C78', size: 21),
        ),
      ),
    );
  }
}

/// Buttons for the days picked most. [original] adds a way back to the stored day; without it
/// a calendar opens every other day.
class DayChips extends ConsumerWidget {
  /// Creates the buttons.
  const DayChips({required this.value, required this.onChanged, this.original, super.key});

  /// The chosen day.
  final String value;

  /// Called with another day.
  final ValueChanged<String> onChanged;

  /// The day a saved record has.
  final String? original;

  Widget _chip({required bool selected, required VoidCallback onTap, required Widget child, String? label}) => Semantics(
    button: true,
    selected: selected,
    label: label,
    child: Material(
      color: selected ? Palette.brand : Palette.card,
      borderRadius: BorderRadius.circular(16),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Container(
          height: 44,
          alignment: Alignment.center,
          padding: const EdgeInsets.symmetric(horizontal: 8),
          child: FittedBox(
            fit: BoxFit.scaleDown,
            child: DefaultTextStyle.merge(
              style: TextStyle(fontSize: 13, fontWeight: selected ? FontWeight.w600 : FontWeight.w500, color: selected ? Colors.white : Palette.ink),
              child: child,
            ),
          ),
        ),
      ),
    ),
  );

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final near = [
      (l.t('common.today'), l.today, 9),
      (l.t('common.yesterday'), addDays(l.today, -1), 9),
      (l.t('common.twoDaysAgo'), addDays(l.today, -2), 12),
      if (original case final day?) (l.t('common.originalDate'), day, 10),
    ];
    // The original day may also be today; only one button is lit.
    final active = value == original ? near.length - 1 : near.indexWhere((item) => item.$2 == value);
    return Row(
      children: [
        for (final (index, (label, day, flex)) in near.indexed) ...[
          if (index > 0) const SizedBox(width: 6),
          Expanded(
            flex: flex,
            child: _chip(selected: index == active, onTap: () => onChanged(day), child: Text(label)),
          ),
        ],
        if (original == null) ...[
          const SizedBox(width: 6),
          Expanded(
            flex: 6,
            child: _chip(
              selected: active < 0,
              label: l.t('common.date'),
              onTap: () async {
                final picked = await pickDay(context, value: value);
                if (picked != null) onChanged(picked);
              },
              child: active < 0 ? Text(l.date(value)) : const Line(LineIcon.calendar, size: 18, color: Palette.brand),
            ),
          ),
        ],
      ],
    );
  }
}
