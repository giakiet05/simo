import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:simo_mobile/core/config.dart';
import 'package:simo_mobile/core/days.dart';
import 'package:simo_mobile/core/formula.dart';
import 'package:simo_mobile/core/ids.dart';
import 'package:simo_mobile/core/limit.dart';
import 'package:simo_mobile/core/schedule.dart';
import 'package:simo_mobile/core/sse.dart';
import 'package:simo_mobile/core/update.dart';
import 'package:simo_mobile/features/transactions/filter.dart';
import 'package:simo_mobile/ui/charts.dart';
import 'package:simo_mobile/ui/glyph.dart';
import 'package:simo_mobile/ui/line_icon.dart';
import 'package:simo_mobile/ui/svg_path.dart';

import 'support.dart';

const _marks = (group: ',', decimal: '.');

AmountInput _type(String keys) => keys.split(' ').fold(AmountInput('', _marks), (input, key) => input.press(key));

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('formula', () {
    test('computes with the usual precedence', () {
      expect(evaluate('45,000+20,000×2', _marks), 85000);
      expect(evaluate('100÷3', _marks), 33.33);
      expect(evaluate('1.5×2', _marks), 3);
      expect(evaluate('1,500.5', _marks), 1500.5);
    });

    test('refuses what is not a finished calculation', () {
      for (final text in ['', '5+', '×5', '5++5', '5÷0', 'abc', '1 2a']) {
        expect(evaluate(text, _marks), isNull, reason: text);
      }
    });
  });

  group('calculator', () {
    test('groups digits and keeps the formula', () {
      final input = _type('4 5 000 + 1 2 000');
      expect(input.text, '45,000+12,000');
      expect(input.amount, '57000');
      expect(input.formula, '45000+12000');
    });

    test('a second sign replaces the first', () => expect(_type('5 + ×').text, '5×'));
    test('nothing starts with zeros', () => expect(_type('000 0 5').text, '5'));
    test('= turns the calculation into its result', () {
      final input = _type('1 0 × 3 =');
      expect(input.text, '30');
      expect(input.formula, isNull);
    });
    test('a plain number has no formula', () => expect(_type('5 0 000').formula, isNull));
    test('says what is wrong', () {
      expect(_type('C').problem, 'err.amountRequired');
      expect(_type('5 +').problem, 'err.formula');
      expect(_type('5').problem, isNull);
    });
    test('shows a saved amount', () {
      expect(AmountInput.saved('45000.00', _marks).text, '45,000');
      expect(AmountInput.saved('65000', _marks, formula: '45000+20000').text, '45,000+20,000');
      expect(AmountInput.saved('0', _marks).isEmpty, isTrue);
    });

    test('numbers above the limit cannot be typed', () {
      final full = _type('9 9 9 9 9 9 9 9 9');
      expect(full.text, '999,999,999');
      for (final key in ['9', '00', '000']) {
        expect(full.refuses(key), isTrue);
        expect(full.press(key).text, full.text);
      }
      final product = full.press('×').press('2');
      expect([product.isTooLarge, product.problem], [true, 'err.amount.OUT_OF_RANGE']);
      expect(product.press('=').text, product.text);
      expect(product.press('⌫').press('⌫').problem, isNull);
      final balance = AmountInput('', _marks, max: maxBalance).press('999').press('000').press('000').press('000');
      expect([balance.amount, balance.problem, balance.refuses('0')], ['999000000000', null, true]);
    });
  });

  group('days', () {
    test('months of every length', () {
      expect(monthRange('2028-02'), (from: '2028-02-01', to: '2028-02-29'));
      expect(monthRange('2026-12'), (from: '2026-12-01', to: '2026-12-31'));
      expect(addMonths('2026-01', -1), '2025-12');
    });
    test('a week starts on Monday', () {
      expect(Period.thisWeek.range('2026-12-27'), (from: '2026-12-21', to: '2026-12-27'));
      expect(Period.allTime.range('2026-12-27'), isNull);
    });
    test('last year is the whole year before', () {
      expect(Period.lastYear.range('2026-12-27'), (from: '2025-01-01', to: '2025-12-31'));
    });
  });

  group('formats', () {
    test('Vietnamese', () async {
      final l = await formats();
      expect(l.today, '2026-12-25');
      expect(l.money('1250000'), '1,250,000đ');
      expect(l.signed('-500'), '−500đ');
      expect(l.signed('500'), '+500đ');
      expect(l.brief('4550000'), '4.55 tr');
      expect(l.ratio('500000', '2000000'), '0.5 / 2 tr');
      expect(l.compact('2500000'), '2.5tr');
      expect(l.relative('2026-12-24'), 'Hôm qua');
      expect(l.relative('2025-12-24'), '24/12/2025');
      expect(l.dayTitle('2026-12-22'), 'Thứ Ba, 22/12');
      expect(l.dayTitle('2025-12-12'), 'Thứ Sáu, 12/12/2025');
      expect(l.dayTitle('2025-12-12', withYear: false), 'Thứ Sáu, 12/12');
      expect(l.month('2026-12'), 'Tháng 12, 2026');
      expect(l.monthName('2025-01'), 'Tháng 1');
      expect(l.monthInline('2026-12'), 'tháng 12');
      expect(l.monthInline('2025-01'), 'tháng 1, 2025');
      expect(l.tick('21240000'), '21.2tr');
      expect(l.flow('expense', '45000'), '−45,000đ');
      expect(l.flow('income', '45000'), '+45,000đ');
      expect(l.flow('expense', '0'), '0đ');
      expect(l.instant('2026-12-24T18:30:00Z'), '01:30, 25/12/2026');
    });
    test('English with another currency', () async {
      final l = await formats(language: 'en', currency: 'USD');
      expect(l.money('1250.5'), r'$1,250.50');
      expect(l.brief('45000'), '45k');
      expect(l.month('2026-12'), 'December 2026');
      expect(l.monthName('2026-12'), 'December');
    });
  });

  test('a limit is close from three quarters on', () {
    expect(limitUse(2999, 4000).state, LimitState.ok);
    expect(limitUse(3000, 4000).state, LimitState.near);
    expect(limitUse(4000, 4000).state, LimitState.near);
    expect(limitUse(4320, 4000), (percent: 108.0, over: 320.0, state: LimitState.over));
    expect(limitUse(0, 0), (percent: 0.0, over: 0.0, state: LimitState.ok));
  });

  test('schedules in words', () async {
    final l = await formats();
    String say(Schedule schedule) => schedule.describe(l);
    expect(say(const Schedule(frequency: 'day')), 'Mỗi ngày');
    expect(say(const Schedule(frequency: 'day', weekdays: [2, 3, 4, 5, 6, 7])), 'Mỗi ngày trừ T2');
    expect(say(const Schedule(frequency: 'week', weekdays: [1, 2, 3, 4, 5])), 'T2 đến T6');
    expect(say(const Schedule(frequency: 'month', monthDay: 5)), 'Ngày 5 mỗi tháng');
    expect(const Schedule(frequency: 'week', weekdays: [1]), Schedule(frequency: 'week', weekdays: [1].toList()));
  });

  test('ids are UUIDv7 and never repeat', () {
    final ids = {for (var i = 0; i < 500; i++) newId()};
    expect(ids, hasLength(500));
    expect(ids, everyElement(matches(RegExp(r'^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$'))));
  });

  test('reads events across chunk borders and skips comments', () async {
    final chunks = [': keep-alive\n\nevent: text_delta\nda', 'ta: {"text":"xin"}\n', '\nevent: done\ndata: {}\n\n'];
    final events = await readEvents(Stream.fromIterable(chunks)).toList();
    expect([for (final event in events) event.name], ['text_delta', 'done']);
    expect(events.first.data['text'], 'xin');
  });

  group('ring', () {
    RingPart part(String name, double total) => (key: name, name: name, color: null, total: total);
    test('joins small parts and leaves out empty ones', () {
      final (:parts, :small) = ringParts([part('bills', 2), part('home', 60), part('gym', 0), part('food', 35), part('bus', 3)]);
      expect([for (final item in parts) item.name], ['home', 'food']);
      expect([for (final item in small) item.name], ['bus', 'bills']);
    });
    test('keeps a single small part', () {
      final (:parts, :small) = ringParts([part('home', 98), part('bus', 2)]);
      expect(parts, hasLength(2));
      expect(small, isEmpty);
    });
  });

  test('a filter knows its period', () {
    const today = '2026-12-25';
    expect(periodOf(const TransactionFilter(), today), Period.allTime);
    expect(periodOf(const TransactionFilter(month: '2026-12'), today), Period.thisMonth);
    expect(periodOf(const TransactionFilter(month: '2026-03'), today), Period.pickMonth);
    expect(periodOf(const TransactionFilter(from: '2025-01-01', to: '2025-12-31'), today), Period.lastYear);
    expect(periodOf(const TransactionFilter(from: '2026-03-02', to: '2026-03-04'), today), Period.custom);
    const filter = TransactionFilter(month: '2026-03', kind: 'expense', walletId: 'w', min: '5', text: 'a');
    expect(filter.count, 4);
    expect(filter.without(time: true, amount: true).path, '/transactions?kind=expense&wallet_id=w&q=a');
  });

  test('chart steps are round numbers', () {
    for (final (value, step) in [(7.0, 10.0), (20.0, 20.0), (35.0, 50.0)]) {
      expect(niceStep(value), step);
    }
  });

  test('every icon can be drawn', () async {
    await IconSet.load();
    for (final icon in LineIcon.values) {
      // A straight line has no area, so the size is what counts.
      expect(svgPath(icon.path).getBounds().longestSide, greaterThan(0), reason: icon.name);
    }
  });

  test('every text used in the code exists in both languages', () async {
    final keys = <String>{};
    for (final file in Directory('lib').listSync(recursive: true).whereType<File>()) {
      if (!file.path.endsWith('.dart')) continue;
      final pattern = RegExp(
        r"'((?:nav|common|auth|net|home|tx|stats|wallet|move|transfer|adjust|category|look|goal|recurring|freq|debt|limit|quick|settings|ai|op|err|app)\.(?!dart)[\w.]+)'",
      );
      keys.addAll(pattern.allMatches(file.readAsStringSync()).map((match) => match[1]!));
    }
    expect(keys.length, greaterThan(200));
    for (final language in ['vi', 'en']) {
      final l = await formats(language: language);
      expect(keys.where((key) => !l.has(key)), isEmpty, reason: language);
    }
  });

  test('the version matches the package', () {
    expect(File('pubspec.yaml').readAsStringSync(), contains('version: ${Config.version}+'));
  });

  group('schedule nextAfterManualRun', () {
    test('advances only when running inside the same period (Option A)', () {
      const monthly1 = Schedule(frequency: 'month', monthDay: 1);
      const monthly2 = Schedule(frequency: 'month', monthDay: 2);
      const weeklyFri = Schedule(frequency: 'week', weekdays: [5]);
      const weeklyMwf = Schedule(frequency: 'week', weekdays: [1, 3, 5]);
      const yearly = Schedule(frequency: 'year', monthDay: 15);
      const daily = Schedule(frequency: 'day');

      expect(monthly1.nextAfterManualRun('2027-01-01', '2026-12-31'), '2027-01-01');
      expect(monthly2.nextAfterManualRun('2027-01-02', '2027-01-01'), '2027-02-02');
      expect(monthly2.nextAfterManualRun('2027-02-02', '2027-01-05'), '2027-02-02');
      expect(weeklyFri.nextAfterManualRun('2027-01-08', '2027-01-04'), '2027-01-15');
      expect(weeklyMwf.nextAfterManualRun('2027-01-04', '2027-01-03'), '2027-01-04');
      expect(yearly.nextAfterManualRun('2027-06-15', '2027-01-01'), '2028-06-15');
      expect(daily.nextAfterManualRun('2027-01-01', '2027-01-01'), '2027-01-02');
    });
  });

  group('in-app update helpers', () {
    test('compares semantic versions with or without leading v', () {
      expect(isNewerVersion('0.1.7', '0.1.6'), isTrue);
      expect(isNewerVersion('v0.1.10', '0.1.9'), isTrue);
      expect(isNewerVersion('v0.2.0', '0.1.99'), isTrue);
      expect(isNewerVersion('0.1.6', '0.1.6'), isFalse);
      expect(isNewerVersion('v0.1.5', '0.1.6'), isFalse);
    });

    test('picks the APK matching the device ABI with arm64 fallback', () {
      final assets = [
        {'name': 'app-armeabi-v7a-direct-release.apk', 'browser_download_url': 'https://example.test/v7a.apk'},
        {'name': 'app-arm64-v8a-direct-release.apk', 'browser_download_url': 'https://example.test/arm64.apk'},
        {'name': 'checksums.txt', 'browser_download_url': 'https://example.test/checksums.txt'},
      ];
      expect(pickApkUrl(assets, 'arm64-v8a'), 'https://example.test/arm64.apk');
      expect(pickApkUrl(assets, 'armeabi-v7a'), 'https://example.test/v7a.apk');
      expect(pickApkUrl(assets, 'x86_64'), 'https://example.test/arm64.apk');
      expect(pickApkUrl([], 'arm64-v8a'), isNull);
    });
  });
}
