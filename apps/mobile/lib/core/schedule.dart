import 'dart:math';

import 'days.dart';
import 'l10n.dart';

/// Every ISO weekday.
const allWeekdays = [1, 2, 3, 4, 5, 6, 7];

/// How often a recurring rule runs. The server owns the calculation of dates.
class Schedule {
  /// Creates a schedule.
  const Schedule({required this.frequency, this.every = 1, this.weekdays, this.monthDay});

  /// 'day', 'week', 'month' or 'year'.
  final String frequency;

  /// Number of days, weeks, months or years between two runs.
  final int every;

  /// Days of the week it runs on, or null when they do not matter.
  final List<int>? weekdays;

  /// Day of the month, for monthly and yearly rules.
  final int? monthDay;

  /// The fields of the API.
  Map<String, Object?> toJson() => {'frequency': frequency, 'every': every, 'weekdays': weekdays, 'month_day': monthDay};

  String get _key => toJson().toString();

  @override
  bool operator ==(Object other) => other is Schedule && other._key == _key;

  @override
  int get hashCode => _key.hashCode;

  @override
  String toString() => _key;

  /// Describes the schedule in words, for example "Mỗi ngày trừ T2".
  String describe(L10n l) {
    final days = weekdays ?? const [];
    final names = days.map(l.weekdayName).join(', ');
    final day = monthDay ?? 1;
    switch (frequency) {
      case 'month':
        return every > 1 ? l.t('freq.everyNMonths', {'count': every, 'day': day}) : l.t('freq.monthly', {'day': day});
      case 'year':
        return every > 1 ? l.t('freq.everyNYears', {'count': every}) : l.t('freq.yearly');
      case 'day' when every > 1:
        return l.t('freq.everyNDays', {'count': every});
      case 'week' when every > 1:
        return l.t('freq.everyNWeeks', {'count': every, 'days': names});
    }
    if (days.isEmpty || days.length == 7) return l.t(frequency == 'day' ? 'freq.everyDay' : 'freq.week');
    if (days.join() == '12345') return l.t('freq.weekdays');
    if (days.join() == '67') return l.t('freq.weekend');
    if (days.length >= 5) {
      return l.t('freq.everyDayBut', {'days': allWeekdays.where((day) => !days.contains(day)).map(l.weekdayName).join(', ')});
    }
    return l.t('freq.onDays', {'days': names});
  }

  static String _clampDay(String month, int day) {
    final last = int.parse(monthRange(month).to.substring(8));
    return '$month-${min(day, last).toString().padLeft(2, '0')}';
  }

  /// Returns the run after [date] on this schedule.
  String nextRun(String date) {
    final step = every < 1 ? 1 : every;
    final days = weekdays ?? const [];
    final day = monthDay ?? int.parse(date.substring(8));
    switch (frequency) {
      case 'month':
        return _clampDay(addMonths(monthOf(date), step), day);
      case 'year':
        return _clampDay(addMonths(monthOf(date), 12 * step), day);
      case 'week':
        if (days.isEmpty) return addDays(date, 7 * step);
        for (var cursor = addDays(date, 1); weekday(cursor) != 1; cursor = addDays(cursor, 1)) {
          if (days.contains(weekday(cursor))) return cursor;
        }
        var next = addDays(date, 1 - weekday(date) + 7 * step);
        while (!days.contains(weekday(next))) {
          next = addDays(next, 1);
        }
        return next;
      default:
        if (days.isEmpty) return addDays(date, step);
        var next = addDays(date, 1);
        while (!days.contains(weekday(next))) {
          next = addDays(next, 1);
        }
        return next;
    }
  }

  /// Reports whether [a] and [b] fall in the same period of this schedule.
  bool samePeriod(String a, String b) => switch (frequency) {
    'month' => monthOf(a) == monthOf(b),
    'year' => a.substring(0, 4) == b.substring(0, 4),
    'week' => addDays(a, 1 - weekday(a)) == addDays(b, 1 - weekday(b)),
    _ => a == b,
  };

  /// Computes the next run after manually running an active rule on [today].
  /// Mirrors recurring.Schedule.NextAfterManualRun on the server.
  String nextAfterManualRun(String nextRunOn, String today) => samePeriod(nextRunOn, today) ? nextRun(nextRunOn) : nextRunOn;
}
