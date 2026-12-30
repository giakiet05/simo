import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/data.dart';
import '../core/l10n.dart';
import '../core/models.dart';
import 'glyph.dart';
import 'limit.dart';
import 'theme.dart';

/// Values of a [CategoryBars] line.
typedef CategoryBar = ({String? id, String? name, String? icon, String? color, double total, double? limit});

/// Converts a total of the API.
CategoryBar barOf(CategoryTotal item) => (
  id: item.categoryId ?? uncategorizedId,
  name: item.name,
  icon: item.icon,
  color: item.color,
  total: double.parse(item.total),
  limit: item.limit == null ? null : double.parse(item.limit!),
);

/// Spending by category. The largest one fills the width; a limit shows how much of it is used.
class CategoryBars extends ConsumerWidget {
  /// Creates the bars. [below] adds something under one line.
  const CategoryBars(this.items, {this.onPick, this.below, this.hidden = false, super.key});

  /// The lines.
  final List<CategoryBar> items;

  /// Called with the id of a tapped line.
  final ValueChanged<String>? onPick;

  /// Content under a line, or null.
  final Widget? Function(CategoryBar item)? below;

  /// Whether money amounts are masked. Bars and limit percentages remain visible.
  final bool hidden;

  static const _hiddenAmount = '••••••';

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final scale = items.fold(1.0, (largest, item) => max(largest, item.total));
    return Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [for (final item in items) _line(item, scale, l)]);
  }

  Widget _line(CategoryBar item, double scale, L10n l) {
    final id = item.id;
    final amountText = hidden ? _hiddenAmount : l.money(item.total);
    return MergeSemantics(
      child: InkWell(
        onTap: id == null || onPick == null ? null : () => onPick!(id),
        borderRadius: BorderRadius.circular(16),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 9),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Tile(item.icon, color: item.color),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      children: [
                        Expanded(
                          child: Text(item.name ?? l.t('common.uncategorized'), maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
                        ),
                        const SizedBox(width: 8),
                        Text(amountText, style: hidden ? Styles.body : Styles.amount(amountText, Styles.body)),
                      ],
                    ),
                    const SizedBox(height: 5),
                    SizedBox(
                      height: 10,
                      child: FractionallySizedBox(
                        alignment: Alignment.centerLeft,
                        widthFactor: (item.total / scale).clamp(0, 1),
                        child: item.total <= 0
                            ? null
                            : Container(
                                constraints: const BoxConstraints(minWidth: 10),
                                decoration: BoxDecoration(color: Palette.brand, borderRadius: BorderRadius.circular(5)),
                              ),
                      ),
                    ),
                    if (item.limit case final limit?) ...[const SizedBox(height: 5), LimitUse(total: item.total, limit: limit, hidden: hidden)],
                    ?below?.call(item),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Spending of every month; the selected one is dark. It scrolls and starts where the
/// selected month is on screen. Bars only show amounts, the month is chosen elsewhere.
class MonthBars extends ConsumerWidget {
  /// Creates the bars.
  const MonthBars({required this.items, required this.selected, this.hidden = false, super.key});

  /// The months, oldest first.
  final List<MonthFlow> items;

  /// The dark month.
  final String selected;

  /// Whether amounts are masked.
  final bool hidden;

  static const _slot = 53.0;
  static const _tallest = 100.0;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final largest = items.fold(1.0, (largest, item) => max(largest, double.parse(item.expense)));
    final after = items.length - 1 - items.indexWhere((item) => item.month == selected);
    return LayoutBuilder(
      builder: (context, box) {
        final slot = max(_slot, box.maxWidth / max(1, items.length));
        final overflow = max(0.0, slot * items.length - box.maxWidth);
        return _FromRight(
          // A new selection is a new view, which starts at its month again.
          key: ValueKey((selected, items.length)),
          offset: min(overflow, max(0.0, slot * (after + 1) - box.maxWidth)),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [for (final (index, item) in items.indexed) _bar(l, item, slot: slot, largest: largest, first: index == 0)],
          ),
        );
      },
    );
  }

  Widget _bar(L10n l, MonthFlow item, {required double slot, required double largest, required bool first}) {
    final active = item.month == selected;
    final amount = double.parse(item.expense);
    final style = TextStyle(fontSize: 12.5, fontWeight: active ? FontWeight.w600 : FontWeight.w400, color: active ? Palette.ink : Palette.muted);
    return Semantics(
      selected: active,
      label: '${l.month(item.month)}${hidden ? '' : ': ${l.money(item.expense)}'}',
      excludeSemantics: true,
      child: SizedBox(
        width: slot,
        child: Column(
          children: [
            SizedBox(
              height: _tallest + 24,
              child: Column(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  FittedBox(child: Text(hidden || amount == 0 ? '' : l.tick(amount), style: style)),
                  const SizedBox(height: 4),
                  Container(
                    width: 30,
                    height: max(3, amount / largest * _tallest),
                    decoration: BoxDecoration(color: active ? Palette.brand : Palette.bar, borderRadius: BorderRadius.circular(9)),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 6),
            Text(l.monthTick(item.month), style: style),
            // The year stands where it starts, so months of two years are not confused.
            Text(first || item.month.endsWith('-01') ? item.month.substring(0, 4) : '', style: Styles.small.copyWith(fontSize: 11)),
          ],
        ),
      ),
    );
  }
}

/// Scrolls sideways, starting [offset] pixels away from the right end.
class _FromRight extends StatefulWidget {
  const _FromRight({required this.offset, required this.child, this.bar = false, super.key});

  final double offset;
  final Widget child;

  /// Always shows how far the content goes.
  final bool bar;

  @override
  State<_FromRight> createState() => _FromRightState();
}

class _FromRightState extends State<_FromRight> {
  late final _controller = ScrollController(initialScrollOffset: widget.offset);

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final view = SingleChildScrollView(controller: _controller, scrollDirection: Axis.horizontal, reverse: true, child: widget.child);
    if (!widget.bar) return view;
    return RawScrollbar(
      controller: _controller,
      thumbVisibility: true,
      trackVisibility: true,
      thickness: 4,
      radius: const Radius.circular(2),
      trackRadius: const Radius.circular(2),
      thumbColor: const Color(0xFF7FA39E),
      trackColor: Palette.rail,
      trackBorderColor: Colors.transparent,
      padding: EdgeInsets.zero,
      child: Padding(padding: const EdgeInsets.only(bottom: 12), child: view),
    );
  }
}

/// One part of a [CategoryRing]. The id is null for money without a category.
typedef RingPart = ({String key, String name, String? color, double total});

/// The largest parts of a ring, with the small ones joined into one.
({List<RingPart> parts, List<RingPart> small}) ringParts(List<RingPart> items) {
  final sorted = [...items.where((item) => item.total > 0)]..sort((a, b) => b.total.compareTo(a.total));
  final whole = sorted.fold(0.0, (sum, item) => sum + item.total);
  final small = [...sorted.where((item) => item.total < whole * CategoryRing.smallest)];
  // Joining a single part would only hide its name.
  if (small.length < 2) return (parts: sorted, small: const []);
  return (parts: [...sorted.take(sorted.length - small.length)], small: small);
}

/// Small dots that tell which of the last months is on screen.
class _MonthDots extends StatelessWidget {
  const _MonthDots({required this.count, required this.active});

  final int count;
  final int active;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    child: Row(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        for (var index = 0; index < count; index++)
          AnimatedContainer(
            duration: const Duration(milliseconds: 160),
            width: index == active ? 18 : 6,
            height: 6,
            margin: const EdgeInsets.symmetric(horizontal: 3),
            decoration: BoxDecoration(color: index == active ? Palette.brand : Palette.rail, borderRadius: BorderRadius.circular(3)),
          ),
      ],
    ),
  );
}

/// Turns a sideways swipe into a step to the month before (-1) or after (1). [months] is how
/// many months exist and [back] how many lie between the shown one and the latest.
class MonthSwipe extends StatelessWidget {
  /// Creates the area.
  const MonthSwipe({required this.months, required this.back, required this.onSwipe, required this.builder, super.key});

  /// How many months there are.
  final int months;

  /// How many months after the shown one there are.
  final int back;

  /// Called with -1 or 1.
  final ValueChanged<int> onSwipe;

  /// Draws what is swiped. It gets the dots of the months to put at its end, or null for one month.
  final Widget Function(Widget? dots) builder;

  static const _dots = 6;

  @override
  Widget build(BuildContext context) {
    final count = min(_dots, max(1, months));
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onHorizontalDragEnd: (details) {
        final speed = details.primaryVelocity ?? 0;
        if (speed.abs() < 120) return;
        // Pulling to the right brings the month before, like turning a page back.
        final step = speed > 0 ? -1 : 1;
        if (step > 0 ? back > 0 : back < months - 1) onSwipe(step);
      },
      child: builder(
        count < 2
            ? null
            : Padding(
                padding: const EdgeInsets.only(top: 14),
                child: _MonthDots(count: count, active: count - 1 - min(back, count - 1)),
              ),
      ),
    );
  }
}

/// How a month divides into categories, as a ring with the total or the picked category inside.
class CategoryRing extends ConsumerWidget {
  /// Creates the ring.
  const CategoryRing({required this.items, required this.kind, required this.picked, required this.onPick, super.key});

  /// Every category with money.
  final List<RingPart> items;

  /// 'expense' or 'income'.
  final String kind;

  /// Key of the highlighted category.
  final String? picked;

  /// Called with the tapped part, or null to show everything again.
  final ValueChanged<String?> onPick;

  /// Parts below this share are joined.
  static const smallest = 0.04;

  /// Key of the joined parts.
  static const rest = 'rest';

  static const _size = 220.0;
  static const _width = 40.0;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final (:parts, :small) = ringParts(items);
    final whole = items.fold(0.0, (sum, item) => sum + item.total);
    final others = small.fold(0.0, (sum, item) => sum + item.total);
    final slices = [...parts, if (small.isNotEmpty) (key: rest, name: l.t('stats.other'), color: null, total: others)];
    final chosen = [...slices, ...small].where((item) => item.key == picked).firstOrNull;
    // A small category is highlighted through the part it was joined into.
    final active = chosen == null ? null : (small.contains(chosen) ? rest : chosen.key);
    String percent(double total) => '${(total / whole * 100).round()}%';
    return Column(
      children: [
        Semantics(
          label: [for (final item in slices) '${item.name} ${percent(item.total)}'].join(', '),
          child: GestureDetector(
            onTapUp: (details) {
              final hit = _partAt(details.localPosition, [for (final item in slices) item.total / whole]);
              onPick(hit == null || slices[hit].key == active ? null : slices[hit].key);
            },
            child: SizedBox.square(
              dimension: _size,
              child: CustomPaint(
                painter: _RingPainter([
                  for (final item in slices)
                    (
                      share: item.total / whole,
                      color: item.key == rest ? Palette.other : readable(item.color == null ? Palette.muted : parseColor(item.color!)),
                      dim: active != null && item.key != active,
                    ),
                ], width: _width),
                child: Center(
                  child: SizedBox(
                    width: _size - 2 * _width - 22,
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Text(
                          chosen?.name ?? l.t(kind == 'income' ? 'tx.totalIncome' : 'tx.totalExpense'),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Styles.small,
                        ),
                        FittedBox(
                          fit: BoxFit.scaleDown,
                          child: Text(
                            l.shortFlow(kind, chosen?.total ?? whole),
                            style: Styles.heading.copyWith(color: kind == 'income' ? Palette.income : Palette.expense),
                          ),
                        ),
                        if (chosen != null) Text(percent(chosen.total), style: Styles.small),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
        if (small.isNotEmpty) ...[
          const SizedBox(height: 12),
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Container(
                width: 10,
                height: 10,
                decoration: BoxDecoration(color: Palette.other, borderRadius: BorderRadius.circular(3)),
              ),
              const SizedBox(width: 7),
              Flexible(child: Text(l.t('stats.otherList', {'names': small.map((item) => item.name).join(', ')}), style: Styles.small)),
            ],
          ),
        ],
      ],
    );
  }

  /// Finds the part under a finger, or null in the middle and outside.
  int? _partAt(Offset position, List<double> shares) {
    final fromCenter = position - const Offset(_size / 2, _size / 2);
    if (fromCenter.distance > _size / 2 || fromCenter.distance < _size / 2 - _width) return null;
    // Parts start at the top and run clockwise.
    var turn = (fromCenter.direction / (2 * pi) + 0.25) % 1;
    for (final (index, share) in shares.indexed) {
      if (turn < share) return index;
      turn -= share;
    }
    return shares.isEmpty ? null : shares.length - 1;
  }
}

class _RingPainter extends CustomPainter {
  const _RingPainter(this.parts, {required this.width});

  final List<({double share, Color color, bool dim})> parts;
  final double width;

  /// Parts from this share on have room for their percentage.
  static const _labeled = 0.07;

  @override
  void paint(Canvas canvas, Size size) {
    final center = size.center(Offset.zero);
    final radius = (size.width - width) / 2;
    final circle = Rect.fromCircle(center: center, radius: radius);
    final gap = parts.length > 1 ? 2 / radius : 0.0;
    var start = -pi / 2;
    for (final part in parts) {
      final sweep = part.share * 2 * pi;
      final paint = Paint()
        ..style = PaintingStyle.stroke
        ..strokeWidth = width
        ..color = part.color.withValues(alpha: part.dim ? 0.25 : 1);
      canvas.drawArc(circle, start + gap / 2, max(0.005, sweep - gap), false, paint);
      if (part.share >= _labeled) {
        final text = TextPainter(
          text: TextSpan(
            text: '${(part.share * 100).round()}%',
            style: Styles.small.copyWith(
              fontFamily: fontFamily,
              fontWeight: FontWeight.w600,
              color: part.dim || part.color.computeLuminance() > 0.4 ? Palette.ink : Colors.white,
            ),
          ),
          textDirection: TextDirection.ltr,
        )..layout();
        text.paint(canvas, center + Offset.fromDirection(start + sweep / 2, radius) - Offset(text.width / 2, text.height / 2));
        text.dispose();
      }
      start += sweep;
    }
  }

  @override
  bool shouldRepaint(_RingPainter old) => !listEquals(old.parts, parts);
}

/// Rounds a scale up to 1, 2, 2.5 or 5 times a power of ten.
double niceStep(double value) {
  final power = pow(10, (log(max(1, value)) / ln10).floor()).toDouble();
  return [1, 2, 2.5, 5, 10].firstWhere((factor) => factor * power >= value, orElse: () => 10) * power;
}

/// Vertical scale shared by the bars, the line and the axis of a [FlowChart].
class _FlowScale {
  _FlowScale(List<MonthFlow> months) {
    final values = [
      for (final month in months) ...[double.parse(month.income), double.parse(month.expense)],
    ];
    final highest = values.fold(1.0, max);
    final step = niceStep(highest / 2);
    top = max(step * 2, highest);
    bottom = months.fold(0.0, (lowest, month) => min(lowest, double.parse(month.net)));
    ticks = [0, step, step * 2];
  }

  static const _above = 12.0;
  static const _below = 52.0;

  late final double top;
  late final double bottom;
  late final List<double> ticks;

  double y(double value, double height) => _above + (top - value) / (top - bottom) * (height - _above - _below);
}

/// Income and expense bars of every month with the net line, all on one axis. The months
/// scroll sideways while the axis stays; the chart starts at the latest month.
class FlowChart extends ConsumerWidget {
  /// Creates the chart.
  const FlowChart({required this.months, required this.selected, required this.onPick, this.height = 330, super.key});

  /// The months, oldest first.
  final List<MonthFlow> months;

  /// The highlighted month.
  final String selected;

  /// Called with a tapped month.
  final ValueChanged<String> onPick;

  /// Height of the chart.
  final double height;

  static const _slot = 47.0;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final scale = _FlowScale(months);
    return SizedBox(
      height: height,
      child: Row(
        children: [
          SizedBox(
            width: 42,
            child: Stack(
              children: [
                for (final tick in scale.ticks)
                  Positioned(
                    top: scale.y(tick, height) - 9,
                    left: 0,
                    right: 4,
                    child: FittedBox(
                      fit: BoxFit.scaleDown,
                      alignment: Alignment.centerLeft,
                      child: Text(l.brief(tick), style: Styles.small),
                    ),
                  ),
              ],
            ),
          ),
          Expanded(
            child: LayoutBuilder(
              builder: (context, box) {
                final slot = max(_slot, box.maxWidth / max(1, months.length));
                return _FromRight(
                  offset: 0,
                  bar: true,
                  child: SizedBox(
                    width: slot * months.length,
                    child: CustomPaint(
                      painter: _FlowPainter(months, selected, scale, slot),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          for (final (index, item) in months.indexed)
                            Expanded(
                              child: Semantics(
                                button: true,
                                selected: item.month == selected,
                                label:
                                    '${l.month(item.month)}: ${l.t('common.income')} ${l.money(item.income)}, '
                                    '${l.t('common.expense')} ${l.money(item.expense)}, ${l.t('common.cashFlow')} ${l.signed(item.net)}',
                                excludeSemantics: true,
                                child: GestureDetector(
                                  behavior: HitTestBehavior.opaque,
                                  onTap: () => onPick(item.month),
                                  child: Align(
                                    alignment: Alignment.bottomCenter,
                                    child: Padding(
                                      padding: const EdgeInsets.only(bottom: 8),
                                      child: Column(
                                        mainAxisSize: MainAxisSize.min,
                                        children: [
                                          Text(
                                            l.monthTick(item.month),
                                            style: TextStyle(
                                              fontSize: 12.5,
                                              color: item.month == selected ? Palette.ink : Palette.muted,
                                              fontWeight: item.month == selected ? FontWeight.w600 : FontWeight.w400,
                                            ),
                                          ),
                                          // The year stands where it starts, so months of two years are not confused.
                                          Text(
                                            index == 0 || item.month.endsWith('-01') ? item.month.substring(0, 4) : '',
                                            style: Styles.small.copyWith(fontSize: 11),
                                          ),
                                        ],
                                      ),
                                    ),
                                  ),
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}

class _FlowPainter extends CustomPainter {
  const _FlowPainter(this.months, this.selected, this.scale, this.slot);

  final List<MonthFlow> months;
  final String selected;
  final _FlowScale scale;
  final double slot;

  @override
  void paint(Canvas canvas, Size size) {
    double y(double value) => scale.y(value, size.height);
    double x(int index) => slot * index + slot / 2;
    final current = months.indexWhere((month) => month.month == selected);
    if (current >= 0) {
      final area = Rect.fromLTWH(slot * current + 1, 0, slot - 2, size.height);
      canvas.drawRRect(RRect.fromRectAndRadius(area, const Radius.circular(14)), Paint()..color = Colors.white);
    }
    for (final tick in scale.ticks) {
      canvas.drawLine(Offset(0, y(tick)), Offset(size.width, y(tick)), strokePaint(tick == 0 ? const Color(0xFF9FB0AD) : const Color(0xFFD5DEDC), 1));
    }
    final width = min(18.0, slot * 0.3);
    for (final (index, month) in months.indexed) {
      for (final (value, left, color) in [
        (double.parse(month.income), x(index) - width - 1, Palette.income),
        (double.parse(month.expense), x(index) + 1, Palette.expense),
      ]) {
        if (value <= 0) continue;
        final bar = Rect.fromLTRB(left, y(value), left + width, y(0));
        // Rounded at the top only, so bars stand on the axis.
        final radius = Radius.circular(min(4, bar.height));
        canvas.drawRRect(RRect.fromRectAndCorners(bar, topLeft: radius, topRight: radius), Paint()..color = color);
      }
    }
    final points = [for (final (index, month) in months.indexed) Offset(x(index), y(double.parse(month.net)))];
    if (points.isEmpty) return;
    final line = Path()..addPolygon(points, false);
    canvas
      ..drawPath(line, strokePaint(Colors.white, 5))
      ..drawPath(line, strokePaint(Palette.ink, 2));
    for (final point in points) {
      canvas
        ..drawCircle(point, 6, Paint()..color = Colors.white)
        ..drawCircle(point, 4, Paint()..color = Palette.ink);
    }
  }

  @override
  bool shouldRepaint(_FlowPainter old) => old.months != months || old.selected != selected || old.slot != slot;
}

/// Spending of this month day by day, the expected rest as a dotted line, and the month before as a level.
class ForecastChart extends ConsumerWidget {
  /// Creates the chart.
  const ForecastChart({
    required this.daily,
    required this.days,
    required this.forecast,
    required this.previous,
    required this.previousName,
    super.key,
  });

  /// Money spent up to each day of the month, until today.
  final List<double> daily;

  /// Days of the month.
  final int days;

  /// Expected spending at the end of the month.
  final double forecast;

  /// Spending of the month before.
  final double previous;

  /// Name of the month before.
  final String previousName;

  @override
  Widget build(BuildContext context, WidgetRef ref) => ExcludeSemantics(
    child: CustomPaint(
      size: const Size(double.infinity, 150),
      painter: _ForecastPainter(
        daily,
        days: days,
        forecast: forecast,
        previous: previous,
        previousName: previousName,
        today: ref.watch(l10nProvider).t('common.today'),
      ),
    ),
  );
}

class _ForecastPainter extends CustomPainter {
  const _ForecastPainter(
    this.daily, {
    required this.days,
    required this.forecast,
    required this.previous,
    required this.previousName,
    required this.today,
  });

  final List<double> daily;
  final int days;
  final double forecast;
  final double previous;
  final String previousName;
  final String today;

  static const _side = 9.0;
  static const _top = 24.0;
  static const _bottom = 24.0;

  /// Writes words with their middle, start or end at [x], and keeps them inside.
  void _write(Canvas canvas, Size size, String words, double x, double y, {double align = 0.5}) {
    final text = TextPainter(
      text: TextSpan(
        text: words,
        style: Styles.small.copyWith(fontFamily: fontFamily, fontSize: 12),
      ),
      textDirection: TextDirection.ltr,
    )..layout();
    text
      ..paint(canvas, Offset((x - text.width * align).clamp(0, max(0, size.width - text.width)), y))
      ..dispose();
  }

  void _dashes(Canvas canvas, Offset from, Offset to, Paint paint, {required double dash, required double gap}) {
    final line = to - from;
    final length = line.distance;
    if (length == 0) return;
    final unit = line / length;
    for (var at = 0.0; at < length; at += dash + gap) {
      canvas.drawLine(from + unit * at, from + unit * min(at + dash, length), paint);
    }
  }

  @override
  void paint(Canvas canvas, Size size) {
    if (daily.isEmpty) return;
    final highest = [1.0, forecast, previous, ...daily].reduce(max);
    double x(int day) => _side + (day - 1) / max(1, days - 1) * (size.width - 2 * _side);
    double y(double value) => _top + (1 - value / highest) * (size.height - _top - _bottom);
    final points = [for (final (index, value) in daily.indexed) Offset(x(index + 1), y(value))];
    final (now, end) = (points.last, Offset(x(days), y(forecast)));
    canvas
      ..drawPath(Path()..addPolygon([Offset(x(1), y(0)), ...points, Offset(now.dx, y(0))], true), Paint()..color = Palette.soft)
      ..drawLine(Offset(_side, y(0)), Offset(size.width - _side, y(0)), strokePaint(Palette.rail, 1));
    if (previous > 0) {
      _dashes(canvas, Offset(_side, y(previous)), Offset(size.width - _side, y(previous)), strokePaint(Palette.muted, 1.2), dash: 3, gap: 4);
      _write(canvas, size, previousName, _side, y(previous) - 19, align: 0);
    }
    canvas.drawPath(Path()..addPolygon(points, false), strokePaint(Palette.brand, 2.5));
    final ended = daily.length >= days;
    if (!ended) {
      _dashes(canvas, now, end, strokePaint(Palette.brand, 2.5), dash: 1, gap: 6);
      canvas
        ..drawCircle(end, 6, Paint()..color = Colors.white)
        ..drawCircle(end, 4.5, strokePaint(Palette.brand, 2.5));
    }
    canvas
      ..drawCircle(now, 6.5, Paint()..color = Colors.white)
      ..drawCircle(now, 5, Paint()..color = Palette.brand);
    final words = size.height - 18;
    // The first and last day are left out where today would cover them.
    if (daily.length > 5) _write(canvas, size, '1', x(1), words);
    if (days - daily.length > 5) _write(canvas, size, '$days', x(days), words);
    _write(canvas, size, today, now.dx, words);
  }

  @override
  bool shouldRepaint(_ForecastPainter old) => !listEquals(old.daily, daily) || old.forecast != forecast || old.previous != previous;
}
