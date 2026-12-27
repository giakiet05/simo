import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:simo_mobile/features/recurring/recurring_pages.dart';
import 'package:simo_mobile/features/recurring/regular_page.dart';

import 'support.dart';

Map<String, Object?> _rule({String id = 'r1', String name = 'Tiền thuê căn hộ', String amount = '7000000'}) => {
  'id': id,
  'kind': 'expense',
  'name': name,
  'amount': amount,
  'category_id': 'c1',
  'category_name': 'Nhà ở',
  'category_icon': 'house',
  'category_color': '#3F58C9',
  'wallet_id': 'w1',
  'wallet_name': 'Tiền mặt',
  'frequency': 'month',
  'every': 1,
  'weekdays': null,
  'month_day': 1,
  'next_run_on': '2027-01-01',
  'is_active': true,
};

Map<String, Object?> _found({
  String key = 'chatgpt plus',
  String name = 'ChatGPT Plus',
  String amount = '499000',
  String? previousAmount,
  String yearly = '5988000',
  String nextOn = '2027-01-03',
}) => {
  'key': key,
  'name': name,
  'kind': 'expense',
  'amount': amount,
  'previous_amount': ?previousAmount,
  'frequency': 'month',
  'count': 4,
  'last_on': '2026-12-03',
  'next_on': nextOn,
  'yearly': yearly,
  'category_id': 'c1',
  'category_icon': 'film',
  'category_color': '#7A45D1',
  'wallet_id': 'w1',
};

Future<void> _openRecurring(WidgetTester tester, FakeServer server, {Size? size}) async {
  await startApp(tester, server);
  final nav = tester.state<NavigatorState>(find.byType(Navigator).first);
  nav.push<void>(MaterialPageRoute<void>(builder: (_) => const RecurringPage()));
  await tester.pumpAndSettle();
  if (size != null) {
    tester.view.physicalSize = size;
    tester.view.devicePixelRatio = 2;
    await tester.pumpAndSettle();
  }
}

void main() {
  testWidgets('shows regular payments banner, price change, ignore and prefilled form', (tester) async {
    final server = FakeServer()
      ..on('GET /recurring-rules', {
        'items': [_rule()],
        'days': 30,
        'upcoming_expense': '7000000',
        'upcoming_income': '0',
      })
      ..on('GET /regular-payments', {
        'yearly': '90936000',
        'found': [_found(), _found(key: 'icloud', name: 'iCloud', amount: '79000', previousAmount: '59000', yearly: '948000', nextOn: '2027-01-08')],
        'tracked': [
          {'rule': _rule(), 'yearly': '84000000'},
        ],
      })
      ..on('POST /regular-payments/ignore', {'key': 'icloud'}, undoId: 'u-ignore')
      ..on('POST /recurring-rules/preview', {'next_run_on': '2027-01-03', 'following': <Object>[]});

    await _openRecurring(tester, server);

    // Banner on RecurringPage shows yearly total and new count badge.
    expect(find.text('Khoản trả đều'), findsOneWidget);
    expect(find.text('90,936,000đ mỗi năm'), findsOneWidget);
    expect(find.text('2 mới'), findsOneWidget);

    // Open RegularPage.
    await tester.tap(find.text('Khoản trả đều'));
    await tester.pumpAndSettle();
    expect(find.byType(RegularPage), findsOneWidget);
    expect(find.text('Mới tìm thấy'), findsOneWidget);
    expect(find.text('Đang có định kỳ'), findsOneWidget);
    expect(find.text('ChatGPT Plus'), findsOneWidget);
    expect(find.text('Trước là 59,000đ'), findsOneWidget);

    // Ignore iCloud sends POST /regular-payments/ignore.
    await tester.tap(find.text('Bỏ qua').last);
    await tester.pumpAndSettle();
    expect(server.sent('POST /regular-payments/ignore'), [
      {'key': 'icloud'},
    ]);

    // Tap Make recurring opens pre-filled RecurringForm with reminder line and no Run now button.
    await tester.tap(find.text('Thêm định kỳ').first);
    await tester.pumpAndSettle();
    expect(find.byType(RecurringForm), findsOneWidget);
    expect(find.text('ChatGPT Plus'), findsOneWidget);
    expect(find.text('Từ 3/1 app tự ghi, bạn không cần ghi tay nữa'), findsOneWidget);
    expect(find.text('Chạy ngay'), findsNothing);
  });

  testWidgets('hides new badge and newly found section when only tracked rules exist', (tester) async {
    final server = FakeServer()
      ..on('GET /recurring-rules', {
        'items': [_rule()],
        'days': 30,
        'upcoming_expense': '7000000',
        'upcoming_income': '0',
      })
      ..on('GET /regular-payments', {
        'yearly': '84000000',
        'found': <Object>[],
        'tracked': [
          {'rule': _rule(), 'yearly': '84000000'},
        ],
      });

    await _openRecurring(tester, server);
    expect(find.text('Khoản trả đều'), findsOneWidget);
    expect(find.textContaining('mới'), findsNothing);

    await tester.tap(find.text('Khoản trả đều'));
    await tester.pumpAndSettle();
    expect(find.text('Mới tìm thấy'), findsNothing);
    expect(find.text('Đang có định kỳ'), findsOneWidget);
  });

  testWidgets('hides regular banner when there are no regular expenses at all', (tester) async {
    final server = FakeServer()
      ..on('GET /recurring-rules', {'items': <Object>[], 'days': 30, 'upcoming_expense': '0', 'upcoming_income': '0'})
      ..on('GET /regular-payments', {'yearly': '0', 'found': <Object>[], 'tracked': <Object>[]});

    await _openRecurring(tester, server);
    expect(find.text('Khoản trả đều'), findsNothing);
  });

  testWidgets('renders cleanly on a 360px screen without overflow', (tester) async {
    final server = FakeServer()
      ..on('GET /recurring-rules', {
        'items': [_rule(amount: '12500000')],
        'days': 30,
        'upcoming_expense': '12500000',
        'upcoming_income': '0',
      })
      ..on('GET /regular-payments', {
        'yearly': '155988000',
        'found': [_found(name: 'ChatGPT Plus Subscription Very Long Name', yearly: '5988000')],
        'tracked': [
          {'rule': _rule(name: 'Tiền thuê căn hộ chung cư cao cấp', amount: '12500000'), 'yearly': '150000000'},
        ],
      });

    // 720 physical px at 2x DPR = 360 logical px.
    await _openRecurring(tester, server, size: const Size(720, 1600));
    await tester.tap(find.text('Khoản trả đều'));
    await tester.pumpAndSettle();

    expect(tester.takeException(), isNull);
    expect(find.text('155,988,000đ'), findsOneWidget);
    expect(find.text('150,000,000đ'), findsOneWidget);
  });
}
