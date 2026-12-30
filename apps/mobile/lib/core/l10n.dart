import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:intl/intl.dart';

import 'days.dart';
import 'formula.dart';

/// Texts of every language, shared with the web app.
class Dictionaries {
  Dictionaries._(this._words);

  final Map<String, Map<String, String>> _words;

  /// Languages of the interface.
  static const languages = ['vi', 'en'];

  /// Loads the texts and the calendar names.
  static Future<Dictionaries> load() async {
    final words = <String, Map<String, String>>{};
    for (final language in languages) {
      await initializeDateFormatting(language);
      final source = await rootBundle.loadString('packages/simo_shared/i18n/$language.json');
      words[language] = Map<String, String>.from(jsonDecode(source) as Map);
    }
    return Dictionaries._(words);
  }
}

const _units = {
  'vi': [(1e9, ' tỷ'), (1e6, ' tr'), (1e3, 'k')],
  'en': [(1e9, 'b'), (1e6, 'm'), (1e3, 'k')],
};

/// From here an amount no longer fits a tight place in full.
const _long = 1e10;

/// Every language, currency and calendar rule of the signed-in user.
class L10n {
  /// Creates the rules. [now] is the present instant and [utcOffset] the user's zone.
  L10n(Dictionaries dictionaries, {required this.language, required this.currency, required this.utcOffset, required DateTime now})
    : _words = dictionaries._words[language]!,
      today = toDay(now.toUtc().add(utcOffset));

  final Map<String, String> _words;

  /// 'vi' or 'en'.
  final String language;

  /// ISO code of the currency symbol.
  final String currency;

  /// Offset of the user's time zone.
  final Duration utcOffset;

  /// The current day of the user.
  final String today;

  /// How numbers are written, alike in every language.
  Separators get separators => const (group: ',', decimal: '.');

  /// Reports whether a computed name has a text.
  bool has(String key) => _words.containsKey(key);

  /// Returns a text with its {name} placeholders filled in.
  String t(String key, [Map<String, Object> values = const {}]) {
    final text = _words[key];
    assert(text != null, 'Missing text: $key');
    return (text ?? key).replaceAllMapped(RegExp(r'\{(\w+)\}'), (match) => '${values[match[1]] ?? match[0]}');
  }

  String _number(num value) => NumberFormat('#,##0.##', 'en').format(value);

  /// Formats a number without a currency.
  String number(Object value) => _number(_num(value));

  static num _num(Object? value) => value is num ? value : num.parse('${value ?? 0}');

  /// Formats an amount with its currency, for example 1,250,000đ.
  String money(Object amount) {
    final value = _num(amount);
    final sign = value < 0 ? '−' : '';
    if (currency == 'VND') return '$sign${_number(value.abs())}đ';
    return '$sign${NumberFormat.simpleCurrency(locale: 'en', name: currency).format(value.abs())}';
  }

  /// Formats an amount for a tight place: in full up to 10 billion, then as 12.35 tỷ.
  String short(Object amount) => _num(amount).abs() < _long ? money(amount) : brief(amount);

  /// Formats an income or an expense for a tight place.
  String shortFlow(String kind, Object amount) {
    final value = kind == 'income' || kind == 'refund' ? _num(amount) : -_num(amount);
    return '${value > 0 ? '+' : ''}${short(value)}';
  }

  /// Formats a change with an explicit sign.
  String signed(Object amount) => '${_num(amount) > 0 ? '+' : ''}${money(amount)}';

  List<String> _inUnit(List<num> values) {
    final largest = values.map((value) => value.abs()).reduce((a, b) => a > b ? a : b);
    final (size, unit) = _units[language]!.where((unit) => largest >= unit.$1).firstOrNull ?? (1.0, '');
    return [for (final (index, value) in values.indexed) _number(value / size) + (index == values.length - 1 ? unit : '')];
  }

  /// Formats one amount briefly, for example 45k or 4.55 tr.
  String brief(Object amount) => _inUnit([_num(amount)]).first.replaceFirst('-', '−');

  /// Formats one amount briefly without a space, for the middle of a sentence: 2.5tr.
  String compact(Object amount) => brief(amount).replaceAll(RegExp(r'\s'), '');

  /// Formats an amount for the top of a narrow column, for example 21.2tr.
  String tick(Object amount) {
    final value = _num(amount);
    final (size, unit) = _units[language]!.where((unit) => value.abs() >= unit.$1).firstOrNull ?? (1.0, '');
    return NumberFormat('#,##0.#', 'en').format(value / size).replaceFirst('-', '−') + unit.trim();
  }

  /// Formats an income with a plus sign or an expense with a minus sign.
  String flow(String kind, Object amount) => signed(kind == 'income' || kind == 'refund' ? _num(amount) : -_num(amount));

  /// Formats "spent / limit" briefly in one shared unit.
  String ratio(Object part, Object whole) => _inUnit([_num(part), _num(whole)]).join(' / ');

  /// Formats a day as 24/12, with the year when it is not the current one.
  String date(String day) {
    final value = toDate(day);
    final text = '${value.day}/${value.month}';
    return day.startsWith(today.substring(0, 4)) ? text : '$text/${value.year}';
  }

  /// Formats a day as "today", "yesterday", "tomorrow" or a date.
  String relative(String day) => switch (daysBetween(today, day)) {
    0 => t('common.today'),
    -1 => t('common.yesterday'),
    1 => t('common.tomorrow'),
    _ => date(day),
  };

  /// Formats the next run of something, always close enough to leave the year out.
  String soon(String day) {
    final text = relative(day);
    return text == date(day) ? text.split('/').take(2).join('/') : text.toLowerCase();
  }

  /// Formats a day with its weekday, for example "Thứ Ba, 22/12". [withYear] false leaves
  /// the year out where it is already on screen.
  String dayTitle(String day, {bool withYear = true}) {
    final text = relative(day);
    if (text != date(day)) return text;
    final name = DateFormat.EEEE(language).format(toDate(day));
    return '${toBeginningOfSentenceCase(name)}, ${withYear ? text : text.split('/').take(2).join('/')}';
  }

  /// Formats a month alone, for example "Tháng 12", where the year is already on screen.
  String monthName(String value) {
    final date = toDate('$value-01');
    return language == 'vi' ? t('common.month', {'month': date.month}) : DateFormat.MMMM(language).format(date);
  }

  /// Formats a month with its year, for example "Tháng 12, 2026".
  String month(String value) => '${monthName(value)}${language == 'vi' ? ',' : ''} ${value.substring(0, 4)}';

  /// Formats a month for the middle of a sentence, without the year when it is the current one.
  String monthInline(String value) {
    final text = value.startsWith(today.substring(0, 4)) ? monthName(value) : month(value);
    return language == 'vi' ? text.toLowerCase() : text;
  }

  /// Formats a month for a chart axis.
  String monthTick(String value) => language == 'vi' ? 'T${int.parse(value.substring(5))}' : DateFormat.MMM(language).format(toDate('$value-01'));

  /// Short weekday name; 1 is Monday.
  String weekdayName(int day) {
    if (language == 'vi') return day == 7 ? 'CN' : 'T${day + 1}';
    return const ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'][day - 1];
  }

  DateTime _local(String instant) => DateTime.parse(instant).toUtc().add(utcOffset);

  /// Returns the user's day of an instant.
  String dayOf(String instant) => toDay(_local(instant));

  /// Formats the time of day of an instant.
  String time(String instant) => DateFormat('HH:mm').format(_local(instant));

  /// Formats an instant as a time and a date.
  String instant(String instant) => '${time(instant)}, ${DateFormat('d/M/y').format(_local(instant))}';
}
