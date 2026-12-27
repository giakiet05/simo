import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:simo_mobile/core/data.dart';
import 'package:simo_mobile/core/models.dart';
import 'package:simo_mobile/core/session.dart';
import 'package:simo_mobile/features/assistant/allowance.dart';
import 'package:simo_mobile/features/assistant/assistant_page.dart';
import 'package:simo_mobile/features/assistant/chat.dart';
import 'package:simo_mobile/features/auth/login_page.dart';
import 'package:simo_mobile/features/categories/category_pages.dart';
import 'package:simo_mobile/features/goals/goals_page.dart';
import 'package:simo_mobile/features/manage/quick_entries_page.dart';
import 'package:simo_mobile/features/overview/overview_page.dart';
import 'package:simo_mobile/features/wallets/wallet_form.dart';
import 'package:simo_mobile/ui/charts.dart';
import 'package:simo_mobile/ui/layout.dart';

import 'support.dart';

Future<void> _tap(WidgetTester tester, String text) async {
  await tester.tap(find.text(text).last);
  await tester.pumpAndSettle();
}

Future<void> _tapIcon(WidgetTester tester, String tooltip) async {
  await tester.tap(find.byTooltip(tooltip).last);
  await tester.pumpAndSettle();
}

/// Lets the toast disappear, whose timer would outlive the test.
Future<void> _finish(WidgetTester tester) => tester.pump(const Duration(seconds: 7));

void main() {
  testWidgets('shows the month on the first screen', (tester) async {
    await startApp(tester, FakeServer());
    expect(find.text('500,000đ'), findsOneWidget);
    expect(find.text('Tổng tài sản'), findsOneWidget);
  });

  testWidgets('shows the Google photo, and the first letter without one', (tester) async {
    await startApp(tester, FakeServer());
    expect(find.descendant(of: find.byType(Avatar), matching: find.text('D')), findsOneWidget);

    const url = 'https://photos.example.test/me.jpg';
    await tester.pumpWidget(MaterialApp(home: Avatar(Profile(const {'display_name': 'Demo', 'avatar_url': url}))));
    final photo = tester.widget<Image>(find.byType(Image)).image as NetworkImage;
    expect(photo.url, url);
    expect(find.text('D'), findsNothing);

    // The test client answers every photo with an error, like a phone without a connection.
    await tester.pumpAndSettle();
    expect(find.text('D'), findsOneWidget);
  });

  testWidgets('saves a transaction from the calculator and undoes it', (tester) async {
    final server = FakeServer()
      ..on('POST /transactions', <String, Object>{}, undoId: 'undo-1')
      ..on('POST /undo/undo-1', <String, Object>{});
    await startApp(tester, server);
    await _tapIcon(tester, 'Thêm giao dịch');
    for (final key in ['4', '5', '000', '+', '5', '000']) {
      await tester.tap(find.text(key).last);
      await tester.pump();
    }
    expect(find.text('50,000đ'), findsOneWidget);
    await _tap(tester, 'Ăn uống');
    await _tap(tester, 'Lưu');
    final body = server.sent('POST /transactions').single!;
    expect(body, containsPair('amount', '50000'));
    expect(body, containsPair('formula', '45000+5000'));
    expect(body, containsPair('category_id', 'c1'));
    expect(body, containsPair('wallet_id', 'w1'));
    expect(find.text('Đã lưu 50,000đ'), findsOneWidget);
    await _tap(tester, 'Hoàn tác');
    expect(server.sent('POST /undo/undo-1'), hasLength(1));
    await tester.pump(const Duration(seconds: 3));
    await tester.pumpAndSettle();
    expect(find.text('Đã hoàn tác'), findsNothing, reason: 'a toast leaves after three seconds');
  });

  testWidgets('adding from a wallet or a category has it chosen already', (tester) async {
    final server = FakeServer()
      ..on('GET /wallets', {
        'items': [FakeServer.wallet, FakeServer.bank],
        'total_assets': '3500000',
      })
      ..on('GET /wallets/w2', {...FakeServer.bank, 'inflow': '0', 'outflow': '0'})
      ..on('GET /wallets/w2/movements', {'items': <Object>[]})
      ..on('GET /categories', {
        'items': [
          FakeServer.category,
          {...FakeServer.category, 'id': 'c9', 'kind': 'income', 'name': 'Lương'},
        ],
      })
      ..on('POST /transactions', <String, Object>{});
    await startApp(tester, server);
    Future<void> record() async {
      await _tapIcon(tester, 'Thêm giao dịch');
      await tester.tap(find.text('9').last);
      await tester.pump();
      await _tap(tester, 'Lưu');
      await _finish(tester);
    }

    final usual = tester.getCenter(find.byTooltip('Thêm giao dịch'));
    await _tap(tester, 'Giao dịch');
    expect(tester.getCenter(find.byTooltip('Thêm giao dịch').last), usual);
    await _tap(tester, 'Quản lý');
    await _tap(tester, 'VietinBank');
    expect(tester.getCenter(find.byTooltip('Thêm giao dịch').last), usual, reason: 'the button never moves');
    await record();
    expect(
      server.sent('POST /transactions').last,
      allOf(containsPair('wallet_id', 'w2'), containsPair('kind', 'expense'), containsPair('category_id', null)),
    );
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    await _tap(tester, 'Thu nhập');
    await _tap(tester, 'Lương');
    await tester.ensureVisible(find.text('VietinBank'));
    await tester.pumpAndSettle();
    await _tap(tester, 'VietinBank');
    await record();
    expect(
      server.sent('POST /transactions').last,
      allOf(containsPair('wallet_id', 'w2'), containsPair('kind', 'income'), containsPair('category_id', 'c9')),
    );
  });

  testWidgets('a failed save keeps the form and sends the same id again', (tester) async {
    final server = FakeServer()..on('POST /transactions', <String, Object>{});
    await startApp(tester, server);
    await _tapIcon(tester, 'Thêm giao dịch');
    await _tap(tester, '9');
    server.fail('POST /transactions', 500, 'INTERNAL');
    await _tap(tester, 'Lưu');
    expect(find.text('Lưu và thêm tiếp'), findsOneWidget);
    server.on('POST /transactions', <String, Object>{});
    await _tap(tester, 'Lưu');
    expect(find.text('Lưu và thêm tiếp'), findsNothing);
    final sent = server.sent('POST /transactions');
    expect(sent, hasLength(2));
    expect(sent.first!['id'], sent.last!['id']);
    await _finish(tester);
  });

  testWidgets('asks before typed data is lost', (tester) async {
    await startApp(tester, FakeServer());
    await _tapIcon(tester, 'Thêm giao dịch');
    await _tap(tester, '9');
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.text('Bỏ thay đổi?'), findsOneWidget);
    await _tap(tester, 'Sửa tiếp');
    expect(find.text('Lưu và thêm tiếp'), findsOneWidget);
  });

  testWidgets('keeps the last data on screen while offline', (tester) async {
    final server = FakeServer();
    final container = await startApp(tester, server);
    server.offline = true;
    container.read(revisionProvider.notifier).bump();
    await tester.pumpAndSettle();
    expect(find.text('Mất kết nối'), findsOneWidget);
    expect(find.text('500,000đ'), findsOneWidget);
    server.offline = false;
    await _tap(tester, 'Thử lại');
    expect(find.text('Mất kết nối'), findsNothing);
  });

  testWidgets('an expired session returns to the sign-in screen and removes the data', (tester) async {
    final server = FakeServer();
    final container = await startApp(tester, server);
    expect(container.read(cacheProvider).read('/wallets'), isNotNull);
    server.fail('GET /wallets', 401, 'UNAUTHENTICATED');
    container.read(revisionProvider.notifier).bump();
    await tester.pumpAndSettle();
    expect(find.byType(LoginPage), findsOneWidget);
    expect(container.read(sessionProvider), isNull);
    expect(container.read(cacheProvider).read('/wallets'), isNull);
  });

  testWidgets('lists every month under its year and filters them', (tester) async {
    final server = FakeServer()
      ..on('GET /transactions', {
        'items': [
          FakeServer.transaction('t1', 'Cơm gà', '45000', '2026-12-05'),
          FakeServer.transaction('t2', 'Lương', '9000000', '2026-11-05', kind: 'income'),
          FakeServer.transaction('t3', 'Vé tàu', '700000', '2025-12-30'),
        ],
        'months': [
          {'month': '2026-12', 'income': '0', 'expense': '1200000'},
          {'month': '2026-11', 'income': '9000000', 'expense': '0'},
          {'month': '2025-12', 'income': '0', 'expense': '800000'},
        ],
        'years': [
          {'year': 2026, 'income': '9000000', 'expense': '1300000'},
          {'year': 2025, 'income': '0', 'expense': '900000'},
        ],
        'summary': {'count': 3, 'income': '9000000', 'expense': '745000'},
      });
    await startApp(tester, server);
    await _tap(tester, 'Giao dịch');
    for (final text in ['2026', '−1,300,000đ', 'Tháng 12', '−1,200,000đ', '−45,000đ', '+9,000,000đ', '2025', '−900,000đ', '−700,000đ']) {
      expect(find.text(text), findsWidgets, reason: text);
    }
    expect(find.text('Tổng chi'), findsNothing);
    expect(server.addresses.last.query, isNot(contains('month')));

    // The app uses the real clock.
    final lastYear = DateTime.now().year - 1;
    await _tapIcon(tester, 'Bộ lọc');
    await _tap(tester, 'Năm trước');
    await _tap(tester, 'Áp dụng');
    expect(server.addresses.last.queryParameters, {'from': '$lastYear-01-01', 'to': '$lastYear-12-31'});
    expect(find.text('Tổng chi'), findsOneWidget);
    expect(find.text('−745,000đ'), findsOneWidget);
    await _tap(tester, 'Năm trước');
    expect(find.text('Tổng chi'), findsNothing);
  });

  testWidgets('shows the tapped category in the ring', (tester) async {
    Json total(String id, String name, String amount, num share) => {
      'category_id': id,
      'name': name,
      'icon': 'food',
      'color': '#DF5015',
      'total': amount,
      'count': 1,
      'share': share,
      'limit': null,
      'left': null,
    };
    final server = FakeServer()
      ..on('GET /stats/categories', {
        'items': [total('c1', 'Ăn uống', '900000', 90), total('c2', 'Đi lại', '100000', 10)],
      });
    await startApp(tester, server);
    await _tap(tester, 'Thống kê');
    await _tap(tester, 'Danh mục');
    expect(find.text('Tổng chi'), findsOneWidget);
    expect(find.text('−1,000,000đ'), findsOneWidget);
    await _tap(tester, 'Đi lại');
    expect(find.text('Tổng chi'), findsNothing);
    expect(find.text('−100,000đ'), findsOneWidget);
    expect(find.text('10%'), findsOneWidget);
  });

  testWidgets('entries without a category can be looked at but not edited', (tester) async {
    final none = {
      'category_id': null,
      'name': null,
      'icon': null,
      'color': null,
      'total': '70000',
      'count': 1,
      'share': 100,
      'limit': null,
      'left': null,
    };
    final server = FakeServer()
      ..on('GET /stats/categories', {
        'items': [none],
      });
    await startApp(tester, server);
    await _tap(tester, 'Thống kê');
    await _tap(tester, 'Danh mục');
    await _tap(tester, 'Chưa phân loại');
    expect(find.text('Sửa'), findsNothing);
    await _tap(tester, 'Xem');
    expect(find.text('Chưa phân loại'), findsOneWidget);
    expect(find.text('−70,000đ'), findsOneWidget);
    expect(find.bySemanticsLabel('Sửa danh mục'), findsNothing);
    expect(server.addresses.last.queryParameters, containsPair('category_id', 'none'));
    expect(server.addresses.last.queryParameters, containsPair('kind', 'expense'));
  });

  testWidgets('a transfer is listed without a sign and has its own form', (tester) async {
    final server = FakeServer()
      ..on('GET /wallets', {
        'items': [FakeServer.wallet, FakeServer.bank],
        'total_assets': '3500000',
      })
      ..on('GET /transactions', {
        'items': [FakeServer.transfer('m1', 'Rút ATM', '2000000', '2026-12-05')],
        'months': [
          {'month': '2026-12', 'income': '0', 'expense': '0'},
        ],
        'years': <Object>[],
        'summary': {'count': 1, 'income': '0', 'expense': '0'},
      })
      ..on('PATCH /transfers/m1', <String, Object>{});
    await startApp(tester, server);
    await _tap(tester, 'Giao dịch');
    expect(find.text('2,000,000đ'), findsOneWidget);
    expect(find.text('VietinBank'), findsOneWidget);
    expect(find.text('Tiền mặt'), findsOneWidget);
    await _tap(tester, 'Rút ATM');
    await _tap(tester, 'Hôm nay');
    await _tap(tester, 'Ngày gốc');
    await tester.enterText(find.byType(TextField), 'Rút tiền');
    await tester.pump();
    await _tap(tester, 'Lưu');
    final body = server.sent('PATCH /transfers/m1').single!;
    expect(body, containsPair('from_wallet_id', 'w2'));
    expect(body, containsPair('to_wallet_id', 'w1'));
    expect(body, containsPair('occurred_on', '2026-12-05'));
    expect(body, containsPair('note', 'Rút tiền'));
    await _finish(tester);
  });

  testWidgets('a transfer can be selected, moved to another day and deleted', (tester) async {
    final server = FakeServer()
      ..on('GET /transactions', {
        'items': [FakeServer.transfer('m1', 'Rút ATM', '2000000', '2026-12-05')],
        'months': <Object>[],
        'years': <Object>[],
        'summary': {'count': 1, 'income': '0', 'expense': '0'},
      })
      ..on('POST /transactions/bulk-delete', <String, Object>{});
    await startApp(tester, server);
    await _tap(tester, 'Giao dịch');
    await tester.longPress(find.text('Rút ATM'));
    await tester.pumpAndSettle();
    expect(find.text('Ngày'), findsOneWidget);
    expect(
      [find.text('Ví').evaluate(), find.text('Danh mục').evaluate()],
      everyElement(isEmpty),
      reason: 'a transfer has two wallets and no category',
    );
    await _tap(tester, 'Xóa');
    await _tap(tester, 'Xóa');
    expect(server.sent('POST /transactions/bulk-delete').single, {
      'ids': ['m1'],
    });
    await _finish(tester);
  });

  testWidgets('asks before a transfer empties a wallet', (tester) async {
    final server = FakeServer()
      ..on('GET /wallets', {
        'items': [FakeServer.wallet, FakeServer.bank],
        'total_assets': '3500000',
      })
      ..fail('POST /transfers', 422, 'WALLET_WOULD_BE_NEGATIVE');
    await startApp(tester, server);
    await _tapIcon(tester, 'Thêm giao dịch');
    await _tap(tester, 'Chuyển tiền');
    await _tapIcon(tester, 'Đổi chiều');
    await _tap(tester, '9');
    await _tap(tester, 'Lưu');
    expect(find.text('Ví VietinBank sẽ bị âm'), findsOneWidget);
    server.on('POST /transfers', <String, Object>{});
    await _tap(tester, 'Vẫn chuyển');
    final sent = server.sent('POST /transfers');
    expect([for (final body in sent) body!['allow_negative']], [false, true]);
    expect(sent.last, containsPair('from_wallet_id', 'w2'));
    expect(sent.first!['id'], sent.last!['id']);
    await _finish(tester);
  });

  testWidgets('dragging a category stores the new order', (tester) async {
    final server = FakeServer()
      ..on('GET /categories', {
        'items': [
          FakeServer.category,
          {...FakeServer.category, 'id': 'c2', 'name': 'Đi lại'},
        ],
      })
      ..on('PUT /categories/order', <String, Object>{});
    await startApp(tester, server);
    await _tap(tester, 'Quản lý');
    expect(find.text('Mặc định'), findsOneWidget, reason: 'the default wallet is marked');
    await _tap(tester, 'Sắp xếp');
    expect(find.text('Sắp xếp danh mục'), findsOneWidget);
    final gesture = await tester.startGesture(tester.getCenter(find.byType(ReorderableDragStartListener).first));
    await tester.pump(const Duration(milliseconds: 100));
    for (var i = 0; i < 5; i++) {
      await gesture.moveBy(const Offset(0, 16));
      await tester.pump(const Duration(milliseconds: 50));
    }
    await gesture.up();
    await tester.pumpAndSettle();
    expect(server.sent('PUT /categories/order').single, {
      'kind': 'expense',
      'ids': ['c2', 'c1'],
    });
  });

  testWidgets('a quick entry without a wallet gets the default wallet itself', (tester) async {
    final server = FakeServer()..on('PATCH /quick-entries/q1', <String, Object>{});
    await startApp(tester, server);
    final entry = QuickEntry(const {'id': 'q1', 'name': 'Trà', 'amount': '5000', 'category_id': null, 'wallet_id': null, 'pin_position': null});
    unawaited(openPage<void>(tester.element(find.byType(Scaffold).first), QuickEntryForm(entry: entry)));
    await tester.pumpAndSettle();
    expect(find.text('Tiền mặt'), findsOneWidget);
    await _tap(tester, 'Lưu');
    expect(server.sent('PATCH /quick-entries/q1').single, containsPair('wallet_id', 'w1'));
    await _finish(tester);
  });

  testWidgets('deleting everything is offered only where the server allows it', (tester) async {
    await startApp(tester, FakeServer());
    await tester.tap(find.text('D'));
    await tester.pumpAndSettle();
    expect(find.text('Đăng xuất'), findsOneWidget);
    expect(find.text('Xóa toàn bộ dữ liệu'), findsNothing);
  });

  testWidgets('swiping the ring changes the month', (tester) async {
    final now = DateTime.now();
    final server = FakeServer()
      ..on('GET /stats/cash-flow', {
        'months': [
          for (final offset in [2, 1, 0])
            {'month': DateTime.utc(now.year, now.month - offset).toIso8601String().substring(0, 7), 'income': '0', 'expense': '0', 'net': '0'},
        ],
      })
      ..on('GET /stats/categories', {
        'items': [
          {
            'category_id': 'c1',
            'name': 'Ăn uống',
            'icon': 'food',
            'color': '#DF5015',
            'total': '4320000',
            'count': 1,
            'share': 100,
            'limit': '4000000',
            'left': '-320000',
          },
        ],
      });
    await startApp(tester, server);
    await _tap(tester, 'Thống kê');
    await _tap(tester, 'Danh mục');
    expect(find.text('Hạn mức 4tr, vượt 320,000đ'), findsOneWidget);
    expect(find.text('108%'), findsOneWidget);
    final last = DateTime.utc(now.year, now.month - 1);
    expect(find.textContaining('Tháng ${last.month}, ${last.year}'), findsNothing);
    await tester.fling(find.byType(MonthSwipe), const Offset(200, 0), 900);
    await tester.pumpAndSettle();
    expect(find.textContaining('Tháng ${last.month}, ${last.year}'), findsOneWidget);
  });

  group('forms fit the screen', () {
    for (final (name, page) in [('category', const CategoryForm()), ('wallet', const WalletForm()), ('goal', const GoalForm())]) {
      testWidgets(name, (tester) async {
        await startApp(tester, FakeServer());
        // A phone draws under its status bar and gesture bar.
        tester.view.padding = const FakeViewPadding(top: 94, bottom: 48);
        tester.view.viewPadding = const FakeViewPadding(top: 94, bottom: 48);
        unawaited(openPage<void>(tester.element(find.byType(Scaffold).first), page));
        await tester.pumpAndSettle();
        final list = tester.state<ScrollableState>(find.byType(Scrollable).hitTestable().first);
        expect(list.position.maxScrollExtent, 0);
      });
    }
  });

  testWidgets('back returns to the first tab before leaving', (tester) async {
    await startApp(tester, FakeServer());
    await _tap(tester, 'Giao dịch');
    expect(find.text('Tổng tài sản'), findsNothing);
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(find.text('Tổng tài sản'), findsOneWidget);
  });

  group('assistant', () {
    final confirm = <String, Object?>{
      'type': 'confirm',
      'action_id': 'a1',
      'status': 'pending',
      'payload': {
        'operation': 'wallet_delete',
        'preview': {'operation': 'wallet_delete', 'name': 'Ví cũ', 'icon': 'wallet', 'color': '#2469D6'},
      },
    };

    testWidgets('streams an answer and waits for approval before deleting', (tester) async {
      final server = FakeServer()
        ..on('GET /ai/messages', {'items': <Object>[]})
        ..stream('POST /ai/messages', [
          ('started', {'message_id': 'm2'}),
          ('tool_started', {'tool': 'wallet_delete'}),
          ('text_delta', {'text': 'Xóa ví **này** nhé?'}),
          ('confirm_required', confirm),
          ('done', {'status': 'done'}),
        ])
        ..on('POST /ai/actions/a1/cancel', {'action_id': 'a1', 'status': 'cancelled'});
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      await tester.enterText(find.byType(TextField), 'xóa ví cũ');
      await tester.pump();
      await _tapIcon(tester, 'Gửi');
      expect(server.sent('POST /ai/messages').single!['content'], 'xóa ví cũ');
      expect(find.text('Xóa ví này nhé?', findRichText: true), findsOneWidget);
      expect(find.text('Ví cũ'), findsOneWidget);
      expect(server.requests.where((request) => request.call.startsWith('POST /ai/actions')), isEmpty);
      await _tap(tester, 'Giữ lại');
      expect(server.sent('POST /ai/actions/a1/cancel'), hasLength(1));
      expect(find.text('Đã bỏ qua'), findsOneWidget);
    });

    testWidgets('marks where the memory starts and deletes the chat after asking', (tester) async {
      Json message(String id, String role, String content, String? replyTo) => {
        'id': id,
        'role': role,
        'reply_to': replyTo,
        'content': content,
        'cards': <Object>[],
        'status': 'done',
        'created_at': '2026-12-20T03:00:00Z',
      };
      final server = FakeServer()
        ..on('GET /ai/messages', {
          'items': [
            message('a2', 'assistant', 'Trả lời hai', 'q2'),
            message('q2', 'user', 'Câu hai', null),
            message('a1', 'assistant', 'Trả lời một', 'q1'),
            message('q1', 'user', 'Câu một', null),
          ],
          'remembered_from': 'q2',
        })
        ..on('DELETE /ai/messages', {'deleted': true});
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      final line = tester.getCenter(find.text('AI nhớ từ đây')).dy;
      expect(line, greaterThan(tester.getCenter(find.text('Trả lời một', findRichText: true)).dy));
      expect(line, lessThan(tester.getCenter(find.text('Câu hai')).dy));

      await _tapIcon(tester, 'Xóa đoạn chat');
      expect(find.text('Xóa toàn bộ đoạn chat?'), findsOneWidget);
      expect(server.requests.where((request) => request.call.startsWith('DELETE')), isEmpty);
      server.on('GET /ai/messages', {'items': <Object>[], 'remembered_from': null});
      await _tap(tester, 'Xóa');
      expect(server.requests.where((request) => request.call == 'DELETE /ai/messages'), hasLength(1));
      expect(find.text('Câu một'), findsNothing);
      expect(find.text('Tôi có thể giúp gì cho bạn?'), findsOneWidget);
      expect(find.byTooltip('Xóa đoạn chat'), findsNothing);
    });

    testWidgets('shows what is left of the allowance and stops when nothing is', (tester) async {
      final resetsAt = DateTime.now().toUtc().add(const Duration(hours: 5, minutes: 20)).toIso8601String();
      Json chat(int left) => {
        'items': <Object>[],
        'allowance': {'left_percent': left, 'resets_at': resetsAt},
      };
      final server = FakeServer()..on('GET /ai/messages', chat(64));
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      await _tapIcon(tester, 'Hạn mức hôm nay, còn 64%');
      expect(find.text('còn 64%'), findsOneWidget);
      expect(find.text('sau 5 giờ 20 phút'), findsOneWidget);
      await tester.tapAt(const Offset(20, 500));
      await tester.pumpAndSettle();
      expect(find.text('còn 64%'), findsNothing);
      expect(find.byType(TextField), findsOneWidget);

      await _tapIcon(tester, 'Quay lại');
      server.on('GET /ai/messages', chat(0));
      await _tapIcon(tester, 'Trợ lý AI');
      expect(find.text('Hết hạn mức hôm nay'), findsOneWidget);
      expect(find.byType(TextField), findsNothing);
    });

    test('an allowance kept from an earlier day is full again', () {
      final data = {'left_percent': 0, 'resets_at': '2026-12-27T17:00:00Z'};
      expect(Allowance.of(data, now: DateTime.utc(2026, 12, 27, 16))!.isUsedUp, isTrue);
      final later = Allowance.of(data, now: DateTime.utc(2026, 12, 29, 18))!;
      expect(later.left, 100);
      expect(later.resetsAt, DateTime.utc(2026, 12, 30, 17));
      expect(Allowance.of(null), isNull);
    });

    testWidgets('an unsent question can be sent again with the same id', (tester) async {
      final server = FakeServer()
        ..on('GET /ai/messages', {'items': <Object>[]})
        ..fail('POST /ai/messages', 429, 'AI_BUSY');
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      await _tap(tester, 'Ghi chi tiêu');
      expect(find.textContaining('Chưa gửi'), findsOneWidget);
      await _tap(tester, 'Thử lại');
      final sent = server.sent('POST /ai/messages');
      expect(sent, hasLength(2));
      expect(sent.first!['id'], sent.last!['id']);
    });

    testWidgets('says when the server has no assistant', (tester) async {
      final server = FakeServer()..fail('GET /ai/messages', 503, 'AI_UNAVAILABLE');
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      expect(find.text('Trợ lý AI đang tắt'), findsOneWidget);
      expect(find.byType(TextField), findsNothing);
    });

    testWidgets('draws the cards of an analysis', (tester) async {
      Json card(String type, Json payload) => {'type': type, 'status': 'done', 'action_id': null, 'undo_id': null, 'payload': payload};
      final server = FakeServer()
        ..on('GET /ai/messages', {'items': <Object>[]})
        ..stream('POST /ai/messages', [
          ('started', {'message_id': 'm2'}),
          (
            'card',
            card('limits', {
              'month': '2026-12',
              'items': [
                {
                  'category_id': 'c1',
                  'name': 'Ăn uống',
                  'icon': 'food',
                  'color': '#DF5015',
                  'spent': '4550000',
                  'limit': '6000000',
                  'left': '1450000',
                  'used_percent': 75.8,
                  'state': 'near',
                },
              ],
            }),
          ),
          (
            'card',
            card('month_forecast', {
              'month': '2026-12',
              'spent': '300000',
              'daily': ['100000', '100000', '300000'],
              'forecast': '3100000',
              'days_elapsed': 3,
              'days_left': 28,
              'previous_month': '2026-11',
              'previous_spent': '2000000',
              'low_confidence': false,
            }),
          ),
          (
            'card',
            card('scenario', {
              'changes': [
                {'name': 'Laptop', 'type': 'purchase', 'amount': '25000000', 'on': '2027-01-05', 'kind': 'expense'},
              ],
              'result': {
                'before': {
                  'cash_flow': '3000000',
                  'balance': {'forecast': '40000000'},
                },
                'after': {
                  'cash_flow': '-22000000',
                  'balance': {'forecast': '15000000'},
                },
                'cash_flow_month': '2027-01',
              },
            }),
          ),
          ('done', {'status': 'done'}),
        ]);
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      await tester.enterText(find.byType(TextField), 'mua laptop?');
      await tester.pump();
      await _tapIcon(tester, 'Gửi');
      for (final text in ['Hạn mức 6tr', '76%', '1 trên 1 danh mục', '3.1 tr', 'Laptop', '−22 tr', 'Chỉ thử, chưa ghi gì']) {
        expect(find.text(text, skipOffstage: false), findsOneWidget, reason: text);
      }
    });

    test('names the steps', () {
      expect(stepKey(null), 'ai.thinking');
      expect(stepKey('wallet_view'), 'ai.step.view');
      expect(stepKey('month_forecast'), 'ai.step.analyze');
      expect(stepKey('transaction_create'), 'ai.step.write');
    });

    test('ends a turn that the server cut off', () {
      const turn = LiveTurn(id: 'q', question: '?');
      final events = <(String, Json)>[
        ('started', {'message_id': 'm'}),
        ('text_delta', {'text': 'a'}),
        ('error', {'code': 'AI_TIMEOUT'}),
      ];
      final result = events.fold(turn, (turn, event) => turn.on((name: event.$1, data: event.$2)));
      expect((result.replyId, result.text, result.error, result.ended), ('m', 'a', 'AI_TIMEOUT', true));
      expect(result.end().error, 'AI_TIMEOUT');
    });

    test('splits bold text', () {
      expect(richParts('a **b** c'), [(text: 'a ', bold: false), (text: 'b', bold: true), (text: ' c', bold: false)]);
    });

    testWidgets('manages memories in settings and hides them when AI is off', (tester) async {
      final server = FakeServer()
        ..on('GET /ai/memories', {
          'items': [
            {'id': 'm1', 'content': 'Quẹt thẻ là ví TPBank', 'created_at': '2026-12-27T01:00:00Z', 'updated_at': '2026-12-27T01:00:00Z'},
          ],
          'limit': 50,
        })
        ..on('POST /ai/memories', {
          'id': 'm2',
          'content': 'Lương 18 triệu',
          'created_at': '2026-12-27T02:00:00Z',
          'updated_at': '2026-12-27T02:00:00Z',
        }, undoId: 'u1')
        ..on('PATCH /ai/memories/m1', {
          'id': 'm1',
          'content': 'Quẹt thẻ là ví VCB',
          'created_at': '2026-12-27T01:00:00Z',
          'updated_at': '2026-12-27T03:00:00Z',
        }, undoId: 'u2')
        ..on('DELETE /ai/memories/m1', {'id': 'm1'}, undoId: 'u3')
        ..on('POST /undo/u3', {'undone': true});
      await startApp(tester, server);
      await tester.tap(find.bySemanticsLabel('Cài đặt'));
      await tester.pumpAndSettle();
      expect(find.text('Trợ lý AI'), findsOneWidget);
      expect(find.text('Bộ nhớ'), findsOneWidget);
      expect(find.text('1'), findsOneWidget);

      await _tap(tester, 'Bộ nhớ');
      expect(find.text('Quẹt thẻ là ví TPBank'), findsOneWidget);

      // Add a memory.
      await _tapIcon(tester, 'Thêm điều cần nhớ');
      await tester.enterText(find.byType(TextField), 'Lương 18 triệu');
      await tester.pump();
      await _tap(tester, 'Lưu');
      expect(server.sent('POST /ai/memories'), hasLength(1));

      // Edit and delete with undo.
      await _tap(tester, 'Quẹt thẻ là ví TPBank');
      await _tapIcon(tester, 'Xóa');
      expect(server.sent('DELETE /ai/memories/m1'), hasLength(1));
      await _tap(tester, 'Hoàn tác');
      expect(server.sent('POST /undo/u3'), hasLength(1));
      await _finish(tester);
    });

    testWidgets('shows empty memory state in settings', (tester) async {
      final emptyServer = FakeServer()..on('GET /ai/memories', {'items': <Object>[], 'limit': 50});
      await startApp(tester, emptyServer);
      await tester.tap(find.bySemanticsLabel('Cài đặt'));
      await tester.pumpAndSettle();
      await _tap(tester, 'Bộ nhớ');
      expect(find.text('AI chưa nhớ gì'), findsOneWidget);
      expect(find.text('Mở Trợ lý AI'), findsOneWidget);
    });

    testWidgets('hides memory section when AI is off', (tester) async {
      final offServer = FakeServer()..fail('GET /ai/memories', 503, 'AI_UNAVAILABLE');
      await startApp(tester, offServer);
      await tester.tap(find.bySemanticsLabel('Cài đặt'));
      await tester.pumpAndSettle();
      expect(find.text('Bộ nhớ'), findsNothing);
    });

    testWidgets('draws memory saved and deleted cards in chat', (tester) async {
      Json card(String type, String undoId, String content) => {
        'type': type,
        'status': 'done',
        'action_id': null,
        'undo_id': undoId,
        'payload': {'id': 'm1', 'content': content, 'created_at': '2026-12-27T01:00:00Z', 'updated_at': '2026-12-27T01:00:00Z'},
      };
      final server = FakeServer()
        ..on('GET /ai/messages', {'items': <Object>[]})
        ..stream('POST /ai/messages', [
          ('started', {'message_id': 'm2'}),
          ('card', card('memory_saved', 'u-save', 'Quẹt thẻ là ví TPBank')),
          ('card', card('memory_deleted', 'u-del', 'Lương 18 triệu')),
          ('done', {'status': 'done'}),
        ]);
      await startApp(tester, server);
      await _tapIcon(tester, 'Trợ lý AI');
      await tester.enterText(find.byType(TextField), 'nhớ giùm');
      await tester.pump();
      await _tapIcon(tester, 'Gửi');
      expect(find.text('Quẹt thẻ là ví TPBank'), findsOneWidget);
      expect(find.text('Đã nhớ'), findsOneWidget);
      expect(find.text('Lương 18 triệu'), findsOneWidget);
      expect(find.text('Đã quên'), findsOneWidget);
    });
  });
}
