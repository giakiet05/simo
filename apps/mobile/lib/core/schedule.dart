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
}
