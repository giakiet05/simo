import '../../core/days.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';

/// One category row inside a weekly summary notice card.
class WeekTopCategory {
  /// Creates a category entry.
  const WeekTopCategory({required this.total, this.categoryId, this.name, this.icon, this.color});

  /// Id of the category, or null for uncategorized spending.
  final String? categoryId;

  /// Display name of the category, or null for uncategorized spending.
  final String? name;

  /// Icon name, if any.
  final String? icon;

  /// Hex color, if any.
  final String? color;

  /// Decimal amount spent in this category during the week.
  final String total;
}

/// Localized view model for one notice.
sealed class NoticeView {
  /// Creates a notice view.
  const NoticeView({required this.id, required this.kind, required this.createdDay});

  /// Notice UUID.
  final String id;

  /// Raw notice kind string.
  final String kind;

  /// Calendar day (YYYY-MM-DD) when the notice was created on the user's clock.
  final String createdDay;
}

/// Standard two-line notice row.
class StandardNoticeView extends NoticeView {
  /// Creates a standard notice row.
  const StandardNoticeView({
    required super.id,
    required super.kind,
    required super.createdDay,
    required this.title,
    required this.detail,
    this.icon,
    this.color,
    this.categoryId,
    this.walletId,
    this.missing,
  });

  /// Headline text.
  final String title;

  /// Supporting detail text.
  final String detail;

  /// Category or wallet icon key.
  final String? icon;

  /// Category or wallet hex color.
  final String? color;

  /// Linked category id for limit notices.
  final String? categoryId;

  /// Linked wallet id for shortfall notices.
  final String? walletId;

  /// Decimal missing amount for shortfall notices.
  final String? missing;
}

/// Weekly summary notice card.
class WeekNoticeView extends NoticeView {
  /// Creates a weekly summary card view.
  const WeekNoticeView({
    required super.id,
    required super.createdDay,
    required this.title,
    required this.spent,
    required this.from,
    required this.to,
    required this.top,
    this.comparison,
    this.comparisonLess = false,
  }) : super(kind: 'week');

  /// Card header, e.g. "Week 7/12 to 13/12".
  final String title;

  /// Formatted total spent.
  final String spent;

  /// Formatted comparison line, or null when nothing was spent the week before.
  final String? comparison;

  /// True when spending was lower than the previous week (styled green).
  final bool comparisonLess;

  /// Monday of the summarized week (YYYY-MM-DD).
  final String from;

  /// Sunday of the summarized week (YYYY-MM-DD).
  final String to;

  /// Up to three top spending categories.
  final List<WeekTopCategory> top;
}

String _str(Object? value) => value is String ? value : '';

String? _nullableStr(Object? value) => value is String && value.isNotEmpty ? value : null;

/// Formats a target date relative to the notice's creation day. Uses "today" or
/// "tomorrow" only when viewed on the same calendar day the notice was created.
String formatNoticeWhen(String targetDay, String createdDay, L10n l) {
  if (createdDay == l.today) {
    final diff = daysBetween(createdDay, targetDay);
    if (diff == 0) return l.t('notices.whenToday');
    if (diff == 1) return l.t('notices.whenTomorrow');
  }
  return l.date(targetDay);
}

/// Turns a raw [notice] into localized display fields, or returns null for unknown kinds
/// so older clients safely skip new notice types added by the server.
NoticeView? describeNotice(Notice notice, L10n l) {
  final createdDay = l.dayOf(notice.createdAt);
  final data = notice.data;

  switch (notice.kind) {
    case 'limit_soon':
      final name = _str(data['name']);
      final on = _str(data['on']);
      final limit = _str(data['limit']);
      return StandardNoticeView(
        id: notice.id,
        kind: 'limit_soon',
        createdDay: createdDay,
        title: l.t('notices.limitSoon', {'name': name}),
        detail: l.t('notices.limitSoonText', {'date': l.date(on), 'limit': l.money(limit)}),
        icon: _nullableStr(data['icon']),
        color: _nullableStr(data['color']),
        categoryId: _nullableStr(data['category_id']),
      );
    case 'limit_over':
      final name = _str(data['name']);
      final over = _str(data['over']);
      return StandardNoticeView(
        id: notice.id,
        kind: 'limit_over',
        createdDay: createdDay,
        title: l.t('notices.limitOver', {'name': name}),
        detail: l.t('notices.limitOverText', {'over': l.money(over)}),
        icon: _nullableStr(data['icon']),
        color: _nullableStr(data['color']),
        categoryId: _nullableStr(data['category_id']),
      );
    case 'short':
      final wallet = _str(data['wallet_name']);
      final ruleName = _str(data['rule_name']);
      final on = _str(data['on']);
      final missing = _str(data['missing']);
      return StandardNoticeView(
        id: notice.id,
        kind: 'short',
        createdDay: createdDay,
        title: l.t('notices.short', {'wallet': wallet}),
        detail: l.t('notices.shortText', {'when': formatNoticeWhen(on, createdDay, l), 'name': ruleName, 'missing': l.money(missing)}),
        icon: _nullableStr(data['icon']),
        color: _nullableStr(data['color']),
        walletId: _nullableStr(data['wallet_id']),
        missing: missing,
      );
    case 'price':
      final name = _str(data['name']);
      final amount = _str(data['amount']);
      final before = _str(data['previous_amount']);
      final up = (num.tryParse(amount) ?? 0) > (num.tryParse(before) ?? 0);
      return StandardNoticeView(
        id: notice.id,
        kind: 'price',
        createdDay: createdDay,
        title: l.t(up ? 'notices.priceUp' : 'notices.priceDown', {'name': name}),
        detail: l.t('notices.priceText', {'amount': l.money(amount), 'before': l.money(before)}),
        icon: _nullableStr(data['icon']) ?? 'bill',
        color: _nullableStr(data['color']),
      );
    case 'regular':
      final count = (data['count'] as num?)?.toInt() ?? 1;
      final frequency = _str(data['frequency']);
      final period = l.t(frequency == 'week' ? 'notices.periodWeek' : 'notices.periodMonth');
      return StandardNoticeView(
        id: notice.id,
        kind: 'regular',
        createdDay: createdDay,
        title: count == 1 ? l.t('notices.regular', {'name': _str(data['name']), 'period': period}) : l.t('notices.regularMany', {'count': count}),
        detail: l.t('notices.regularText'),
        icon: _nullableStr(data['icon']) ?? 'bill',
        color: _nullableStr(data['color']),
      );
    case 'week':
      final from = _str(data['from']);
      final to = _str(data['to']);
      final spent = _str(data['spent']);
      final previous = _nullableStr(data['previous']);
      String? comparison;
      var comparisonLess = false;
      if (previous != null) {
        final diff = (num.tryParse(spent) ?? 0) - (num.tryParse(previous) ?? 0);
        if (diff < 0) {
          comparison = l.t('notices.weekLess', {'amount': l.money(diff.abs())});
          comparisonLess = true;
        } else if (diff > 0) {
          comparison = l.t('notices.weekMore', {'amount': l.money(diff)});
        } else {
          comparison = l.t('notices.weekSame');
        }
      }
      final rawTop = data['top'] as List? ?? const [];
      final top = [
        for (final entry in rawTop)
          if (entry is Json)
            WeekTopCategory(
              categoryId: _nullableStr(entry['category_id']),
              name: _nullableStr(entry['name']),
              icon: _nullableStr(entry['icon']),
              color: _nullableStr(entry['color']),
              total: _str(entry['total']),
            ),
      ];
      return WeekNoticeView(
        id: notice.id,
        createdDay: createdDay,
        title: l.t('notices.week', {'from': l.date(from), 'to': l.date(to)}),
        spent: l.money(spent),
        comparison: comparison,
        comparisonLess: comparisonLess,
        from: from,
        to: to,
        top: top,
      );
    default:
      return null;
  }
}
