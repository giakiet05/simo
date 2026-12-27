import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:simo_mobile/core/data.dart';
import 'package:simo_mobile/core/l10n.dart';
import 'package:simo_mobile/core/models.dart';
import 'package:simo_mobile/features/assistant/cards.dart';
import 'package:simo_mobile/features/goals/goals_page.dart';
import 'package:simo_mobile/ui/glyph.dart';
import 'package:simo_mobile/ui/theme.dart';

Future<void> _pumpCard(WidgetTester tester, ChatCard card, {double width = 360}) async {
  tester.view.physicalSize = Size(width * 2, 1600);
  tester.view.devicePixelRatio = 2;
  addTearDown(tester.view.reset);
  late L10n l;
  await tester.runAsync(() async {
    await IconSet.load();
    l = L10n(await Dictionaries.load(), language: 'vi', currency: 'VND', utcOffset: const Duration(hours: 7), now: DateTime.utc(2026, 12, 27, 5));
  });
  await tester.pumpWidget(
    ProviderScope(
      overrides: [l10nProvider.overrideWithValue(l)],
      child: MaterialApp(
        theme: buildTheme(),
        home: Scaffold(
          body: SingleChildScrollView(
            padding: const EdgeInsets.all(16),
            child: CardView(card, onAsk: (_) {}, busy: false),
          ),
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('purchase card renders ok verdict in one column', (tester) async {
    final card = ChatCard({
      'type': 'purchase',
      'payload': {
        'name': 'Tai nghe',
        'amount': '3000000',
        'keep': '7500000',
        'income': {'amount': '18000000', 'day': 5, 'source': 'rule'},
        'day': {
          'on': '2026-12-27',
          'verdict': 'ok',
          'lowest_balance': '28500000',
          'lowest_on': '2027-01-04',
          'reserved_for_goals': '12000000',
          'free': '16500000',
          'from_goals': '0',
          'delays': <Json>[],
        },
        'wait': null,
        'low_confidence': false,
      },
    });
    await _pumpCard(tester, card);
    expect(find.text('Tai nghe'), findsOneWidget);
    expect(find.text('Được'), findsOneWidget);
    expect(find.text('Thấp nhất còn, 4/1'), findsOneWidget);
    expect(find.text('28.5 tr'), findsOneWidget);
    expect(find.text('Đã để dành'), findsOneWidget);
    expect(find.text('Còn dùng được'), findsOneWidget);
    expect(find.text('Để dành mua Tai nghe'), findsNothing);
  });

  testWidgets('purchase card renders two-column not-yet verdict and opens prefilled GoalForm', (tester) async {
    final card = ChatCard({
      'type': 'purchase',
      'payload': {
        'name': 'Laptop',
        'amount': '25000000',
        'keep': '7500000',
        'income': {'amount': '18000000', 'day': 5, 'source': 'stated'},
        'day': {
          'on': '2026-12-27',
          'verdict': 'goals',
          'lowest_balance': '6500000',
          'lowest_on': '2027-01-04',
          'reserved_for_goals': '12000000',
          'free': '-5500000',
          'from_goals': '5500000',
          'delays': [
            {'goal_id': 'g1', 'name': 'iPhone', 'amount': '5500000', 'months': 3},
          ],
        },
        'wait': {
          'on': '2027-04-05',
          'verdict': 'ok',
          'lowest_balance': '30500000',
          'lowest_on': '2027-05-04',
          'reserved_for_goals': '20000000',
          'free': '10500000',
          'from_goals': '0',
          'delays': <Json>[],
        },
        'low_confidence': true,
      },
    });
    await _pumpCard(tester, card, width: 360);
    expect(find.text('Chưa nên'), findsOneWidget);
    expect(find.text('Mua hôm nay'), findsOneWidget);
    expect(find.text('Đợi 5/4'), findsOneWidget);
    expect(find.text('Lấy từ mục tiêu'), findsOneWidget);
    expect(find.text('Chậm 3 tháng'), findsOneWidget);
    expect(find.text('Như cũ'), findsOneWidget);
    expect(find.text('Ít dữ liệu, số này chưa chắc'), findsOneWidget);

    await tester.tap(find.text('Để dành mua Laptop'));
    await tester.pumpAndSettle();
    expect(find.byType(GoalForm), findsOneWidget);
    expect(find.text('Laptop'), findsOneWidget);
    expect(find.textContaining('25,000,000'), findsOneWidget);
  });

  testWidgets('purchase card hides goal rows when user has no goals', (tester) async {
    final card = ChatCard({
      'type': 'purchase',
      'payload': {
        'name': 'Xe đạp',
        'amount': '5000000',
        'keep': '3000000',
        'income': null,
        'day': {
          'on': '2026-12-27',
          'verdict': 'ok',
          'lowest_balance': '10000000',
          'lowest_on': '2027-01-04',
          'reserved_for_goals': '0',
          'free': '10000000',
          'from_goals': '0',
          'delays': <Json>[],
        },
        'wait': null,
        'low_confidence': false,
      },
    });
    await _pumpCard(tester, card);
    expect(find.text('Thấp nhất còn, 4/1'), findsOneWidget);
    expect(find.text('Đã để dành'), findsNothing);
    expect(find.text('Giữ lại 3 tr để chi tiêu'), findsOneWidget);
  });

  testWidgets('limit_plan card renders pending, done with undo, and cancelled states', (tester) async {
    final payload = {
      'items': [
        {'category_id': 'c1', 'name': 'Ăn uống', 'icon': 'food', 'color': '#E0531A', 'usual': '4200000', 'limit': '3370000', 'cut': '830000'},
      ],
      'save': '2000000',
      'freed': '830000',
      'enough': false,
      'months_used': 3,
    };

    await _pumpCard(tester, ChatCard({'type': 'limit_plan', 'action_id': 'a1', 'status': 'pending', 'payload': payload}));
    expect(find.text('Ăn uống'), findsOneWidget);
    expect(find.text('Thường chi 4,200,000đ'), findsOneWidget);
    expect(find.text('3,370,000đ'), findsOneWidget);
    expect(find.text('bớt 830k'), findsOneWidget);
    expect(find.text('Đặt hạn mức'), findsOneWidget);
    expect(find.text('Bỏ qua'), findsOneWidget);

    await _pumpCard(tester, ChatCard({'type': 'limit_plan', 'action_id': 'a1', 'undo_id': 'u1', 'status': 'done', 'payload': payload}));
    expect(find.text('Đã đặt hạn mức'), findsOneWidget);
    expect(find.text('Hoàn tác'), findsOneWidget);

    await _pumpCard(tester, ChatCard({'type': 'limit_plan', 'action_id': 'a1', 'status': 'cancelled', 'payload': payload}));
    expect(find.text('Đã bỏ qua'), findsOneWidget);
  });
}
