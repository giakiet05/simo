import 'package:flutter_test/flutter_test.dart';
import 'package:simo_mobile/features/assistant/chat.dart';
import 'package:simo_mobile/features/assistant/receipt.dart';

void main() {
  const baseDraft = ReceiptDraft(
    shop: 'WinMart',
    kind: 'expense',
    occurredOn: '2026-12-26',
    walletId: 'w1',
    lines: [
      ReceiptLine(name: 'Thịt ba chỉ', amount: '240000', categoryId: 'c1'),
      ReceiptLine(name: 'Nước giặt', amount: '160000', categoryId: 'c2'),
    ],
    discount: '15000',
    fees: '0',
    printedTotal: '385000',
  );

  group('suggestFix', () {
    test('returns null when printedTotal is absent or matches total', () {
      expect(suggestFix(const ReceiptTotals(gross: 400000, discount: 15000, fees: 0, total: 385000, printedTotal: null, groupCount: 2)), isNull);
      expect(suggestFix(const ReceiptTotals(gross: 400000, discount: 15000, fees: 0, total: 385000, printedTotal: 385000, groupCount: 2)), isNull);
    });

    test('rule 1: suggests removing fees when gross - discount == printedTotal', () {
      final fix = suggestFix(const ReceiptTotals(gross: 400000, discount: 15000, fees: 30000, total: 415000, printedTotal: 385000, groupCount: 2));
      expect(fix?.kind, ReceiptFixKind.removeFees);
      expect(fix?.diff, 30000);
    });

    test('rule 2: suggests removing discount when gross + fees == printedTotal', () {
      final fix = suggestFix(const ReceiptTotals(gross: 400000, discount: 15000, fees: 10000, total: 395000, printedTotal: 410000, groupCount: 2));
      expect(fix?.kind, ReceiptFixKind.removeDiscount);
      expect(fix?.diff, -15000);
    });

    test('rule 3: suggests adding item when printedTotal > total', () {
      final fix = suggestFix(const ReceiptTotals(gross: 300000, discount: 0, fees: 0, total: 300000, printedTotal: 325000, groupCount: 1));
      expect(fix?.kind, ReceiptFixKind.addItem);
      expect(fix?.amount, 25000);
    });

    test('rule 4: suggests reducing discount when printedTotal < total', () {
      final fix = suggestFix(const ReceiptTotals(gross: 400000, discount: 10000, fees: 0, total: 390000, printedTotal: 375000, groupCount: 2));
      expect(fix?.kind, ReceiptFixKind.reduceDiscount);
      expect(fix?.amount, 15000);
    });
  });

  test('draftTotals, applyFix, toArguments, and stepKey', () {
    final totals = draftTotals(baseDraft);
    expect(totals.gross, 400000);
    expect(totals.total, 385000);
    expect(totals.groupCount, 2);

    final withItem = applyFix(baseDraft, const ReceiptFix(kind: ReceiptFixKind.addItem, diff: -15000, amount: 15000), 'Món thêm');
    expect(withItem.lines.length, 3);
    expect(draftTotals(withItem).total, 400000);

    final args = baseDraft.toArguments();
    expect(args.containsKey('total'), isFalse);
    expect(args.containsKey('groups'), isFalse);
    expect(args['discount'], '15000');

    expect(stepKey(null, hasImage: true), 'receipt.reading');
    expect(stepKey('receipt_create'), 'receipt.reading');
    expect(stepKey(null), 'ai.thinking');
  });
}
