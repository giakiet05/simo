/// Calendar days are plain `YYYY-MM-DD` text and months `YYYY-MM`, like in the API:
/// they have no time zone, so they never shift.
library;

/// Converts a day to a UTC date for arithmetic.
DateTime toDate(String day) => DateTime.parse('${day}T00:00:00Z');

/// Converts a date back to a day.
String toDay(DateTime date) => date.toIso8601String().substring(0, 10);

/// Moves a day by a number of days.
String addDays(String day, int count) => toDay(toDate(day).add(Duration(days: count)));

/// Counts the days from one day to another.
int daysBetween(String from, String to) => toDate(to).difference(toDate(from)).inDays;

/// Returns the ISO weekday: 1 is Monday, 7 is Sunday.
int weekday(String day) => toDate(day).weekday;

/// Returns the month of a day.
String monthOf(String day) => day.substring(0, 7);

/// Moves a month by a number of months.
String addMonths(String month, int count) {
  final date = toDate('$month-01');
  return monthOf(toDay(DateTime.utc(date.year, date.month + count)));
}

/// First and last day of a period.
typedef DayRange = ({String from, String to});

/// Returns the first and last day of a month.
DayRange monthRange(String month) => (from: '$month-01', to: addDays('${addMonths(month, 1)}-01', -1));

/// Periods offered in the filter and the export. The name is part of the text key.
enum Period {
  allTime,
  today,
  thisWeek,
  thisMonth,
  lastMonth,
  pickMonth,
  thisYear,
  lastYear,
  custom;

  /// Name of its text in the dictionaries.
  String get key => 'tx.$name';

  static DayRange _year(int year) => (from: '$year-01-01', to: '$year-12-31');

  /// Returns the days of the period, or null when it has no fixed ones.
  DayRange? range(String now) {
    switch (this) {
      case today:
        return (from: now, to: now);
      case thisWeek:
        final from = addDays(now, 1 - weekday(now));
        return (from: from, to: addDays(from, 6));
      case thisMonth:
        return monthRange(monthOf(now));
      case lastMonth:
        return monthRange(addMonths(monthOf(now), -1));
      case thisYear:
        return _year(int.parse(now.substring(0, 4)));
      case lastYear:
        return _year(int.parse(now.substring(0, 4)) - 1);
      case allTime || pickMonth || custom:
        return null;
    }
  }
}
