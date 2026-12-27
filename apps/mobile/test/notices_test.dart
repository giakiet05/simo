import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:simo_mobile/core/l10n.dart';
import 'package:simo_mobile/core/models.dart';
import 'package:simo_mobile/features/notices/notice_text.dart';

import 'support.dart';

void main() {
  test('describes every notice kind in Vietnamese and English and ignores unknown kinds', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    final dicts = await Dictionaries.load();
    final sameDay = DateTime.utc(2026, 12, 14, 3); // 10:00 +07:00
    final nextDay = DateTime.utc(2026, 12, 15, 3);
    const createdAt = '2026-12-14T01:00:00Z';

    final vi = L10n(dicts, language: 'vi', currency: 'VND', utcOffset: const Duration(hours: 7), now: sameDay);
    final en = L10n(dicts, language: 'en', currency: 'VND', utcOffset: const Duration(hours: 7), now: sameDay);
    final viLater = L10n(dicts, language: 'vi', currency: 'VND', utcOffset: const Duration(hours: 7), now: nextDay);

    final limitSoon = Notice({
      'id': '1',
      'kind': 'limit_soon',
      'created_at': createdAt,
      'read': false,
      'data': {'category_id': 'c1', 'name': 'Ăn uống', 'icon': 'food', 'color': '#E0531A', 'on': '2026-12-20', 'limit': '6000000'},
    });
    final viSoon = describeNotice(limitSoon, vi)! as StandardNoticeView;
    expect(viSoon.title, 'Ăn uống sắp vượt hạn mức');
    expect(viSoon.detail, 'Khoảng 20/12 là hết 6,000,000đ');
    final enSoon = describeNotice(limitSoon, en)! as StandardNoticeView;
    expect(enSoon.title, 'Ăn uống is heading over its limit');
    expect(enSoon.detail, '6,000,000đ runs out around 20/12');

    final limitOver = Notice({
      'id': '2',
      'kind': 'limit_over',
      'created_at': createdAt,
      'read': false,
      'data': {'category_id': 'c2', 'name': 'Mua sắm', 'over': '320000', 'limit': '2000000'},
    });
    expect((describeNotice(limitOver, vi)! as StandardNoticeView).detail, 'Vượt 320,000đ');
    expect((describeNotice(limitOver, en)! as StandardNoticeView).detail, '320,000đ over');

    final shortfall = Notice({
      'id': '3',
      'kind': 'short',
      'created_at': createdAt,
      'read': false,
      'data': {'wallet_id': 'w1', 'wallet_name': 'MoMo', 'rule_id': 'r1', 'rule_name': 'Netflix', 'on': '2026-12-15', 'missing': '80000'},
    });
    expect((describeNotice(shortfall, vi)! as StandardNoticeView).detail, 'Mai trả Netflix, còn thiếu 80,000đ');
    expect((describeNotice(shortfall, en)! as StandardNoticeView).detail, 'Netflix is due tomorrow, 80,000đ missing');
    expect((describeNotice(shortfall, viLater)! as StandardNoticeView).detail, '15/12 trả Netflix, còn thiếu 80,000đ');

    final priceUp = Notice({
      'id': '4',
      'kind': 'price',
      'created_at': createdAt,
      'read': false,
      'data': {'key': 'icloud', 'name': 'iCloud', 'amount': '79000', 'previous_amount': '59000'},
    });
    expect((describeNotice(priceUp, vi)! as StandardNoticeView).title, 'iCloud tăng giá');
    expect((describeNotice(priceUp, en)! as StandardNoticeView).title, 'iCloud costs more');

    final regularMany = Notice({
      'id': '5',
      'kind': 'regular',
      'created_at': createdAt,
      'read': false,
      'data': {'count': 3},
    });
    expect((describeNotice(regularMany, vi)! as StandardNoticeView).title, 'Tìm thấy 3 khoản trả đều');
    expect((describeNotice(regularMany, en)! as StandardNoticeView).title, '3 regular payments found');

    final week = Notice({
      'id': '6',
      'kind': 'week',
      'created_at': createdAt,
      'read': false,
      'data': {
        'from': '2026-12-07',
        'to': '2026-12-13',
        'spent': '3420000',
        'previous': '4180000',
        'top': [
          {'category_id': 'c1', 'name': 'Ăn uống', 'icon': 'food', 'color': '#E0531A', 'total': '1350000'},
        ],
      },
    });
    final viWeek = describeNotice(week, vi)! as WeekNoticeView;
    expect(viWeek.title, 'Tuần 7/12 đến 13/12');
    expect(viWeek.spent, '3,420,000đ');
    expect(viWeek.comparison, 'Ít hơn tuần trước 760,000đ');
    expect(viWeek.comparisonLess, isTrue);

    final unknown = Notice({'id': '7', 'kind': 'unknown_future', 'created_at': createdAt, 'read': false, 'data': <String, Object>{}});
    expect(describeNotice(unknown, vi), isNull);
  });

  testWidgets('opens empty notices page and toggles settings switches', (tester) async {
    final server = FakeServer()
      ..on('PATCH /me', {
        'id': 'u1',
        'email': 'demo@example.test',
        'display_name': 'Demo',
        'avatar_url': null,
        'language': 'vi',
        'currency': 'VND',
        'timezone': 'Asia/Ho_Chi_Minh',
        'utc_offset_minutes': 420,
        'muted_notices': ['limit'],
        'onboarding': {'has_wallet': true, 'has_transaction': true},
      });
    await startApp(tester, server);

    await tester.tap(find.bySemanticsLabel('Thông báo'));
    await tester.pumpAndSettle();
    expect(find.text('Chưa có thông báo'), findsOneWidget);

    await tester.tap(find.byTooltip('Cài đặt thông báo'));
    await tester.pumpAndSettle();
    expect(find.text('Hạn mức danh mục'), findsOneWidget);
    expect(find.text('Tổng kết tuần'), findsOneWidget);

    await tester.tap(find.byType(Switch).first);
    await tester.pumpAndSettle();
    expect(server.sent('PATCH /me').last!['muted_notices'], ['limit']);
  });

  testWidgets('marks unread notices as read on open and warns on deleted target', (tester) async {
    final nowIso = DateTime.now().toUtc().toIso8601String();
    final server = FakeServer()
      ..on('GET /notices', {
        'items': [
          {
            'id': 'n1',
            'kind': 'limit_over',
            'created_at': nowIso,
            'read': false,
            'data': {'category_id': 'deleted-cat', 'name': 'Cũ', 'over': '100000', 'limit': '500000'},
          },
        ],
        'unread': 1,
      })
      ..on('POST /notices/read', {'read': true});

    await startApp(tester, server);
    expect(find.bySemanticsLabel('Thông báo, có tin chưa đọc'), findsOneWidget);

    await tester.tap(find.bySemanticsLabel('Thông báo, có tin chưa đọc'));
    await tester.pumpAndSettle();
    expect(find.text('Cũ đã vượt hạn mức'), findsOneWidget);
    expect(server.sent('POST /notices/read').single!['through'], 'n1');

    // Tapping a notice whose category was deleted shows the error toast.
    await tester.tap(find.text('Cũ đã vượt hạn mức'));
    await tester.pumpAndSettle();
    expect(find.text('Không còn nữa, có thể đã bị xóa'), findsOneWidget);
    await tester.pump(const Duration(seconds: 7));
  });
}
