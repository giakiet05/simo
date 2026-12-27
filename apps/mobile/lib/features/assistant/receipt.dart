import '../../core/models.dart';

/// Display reference to a wallet or category inside a receipt card.
class ReceiptRef {
  /// Creates a reference.
  const ReceiptRef({required this.id, required this.name, required this.icon, required this.color});

  /// Parses from JSON.
  factory ReceiptRef.fromJson(Json json) => ReceiptRef(
    id: json['id'] as String,
    name: json['name'] as String,
    icon: json['icon'] as String? ?? 'tag',
    color: json['color'] as String? ?? '#0B6F67',
  );

  /// Record identifier.
  final String id;

  /// Display name.
  final String name;

  /// Icon name.
  final String icon;

  /// Hex color string.
  final String color;
}

/// One item on a receipt card or draft.
class ReceiptLine {
  /// Creates a line item.
  const ReceiptLine({required this.name, required this.amount, this.categoryId});

  /// Parses from JSON.
  factory ReceiptLine.fromJson(Json json) =>
      ReceiptLine(name: json['name'] as String, amount: json['amount'] as String, categoryId: json['category_id'] as String?);

  /// Item name.
  final String name;

  /// Line amount as decimal text.
  final String amount;

  /// Category id, or null for uncategorized.
  final String? categoryId;

  /// Returns a copy with updated fields.
  ReceiptLine copyWith({String? name, String? amount, Object? categoryId = _keep}) => ReceiptLine(
    name: name ?? this.name,
    amount: amount ?? this.amount,
    categoryId: identical(categoryId, _keep) ? this.categoryId : categoryId as String?,
  );

  /// Encodes for confirm arguments.
  Json toJson() => {'name': name.trim(), 'amount': formatDecimal(parseAmount(amount)), 'category_id': categoryId};
}

const _keep = Object();

/// Category group computed by the server for a receipt card.
class ReceiptGroup {
  /// Creates a group.
  const ReceiptGroup({required this.category, required this.names, required this.gross, required this.amount});

  /// Parses from JSON.
  factory ReceiptGroup.fromJson(Json json) => ReceiptGroup(
    category: json['category'] == null ? null : ReceiptRef.fromJson(json['category'] as Json),
    names: [for (final item in json['names'] as List<dynamic>) item as String],
    gross: json['gross'] as String,
    amount: json['amount'] as String,
  );

  /// Category reference, or null for uncategorized.
  final ReceiptRef? category;

  /// Item names in this group.
  final List<String> names;

  /// Sum of printed prices before discount/fees.
  final String gross;

  /// Final transaction amount for this group.
  final String amount;
}

/// Duplicate warning attached to a receipt card.
class ReceiptDuplicate {
  /// Creates a duplicate warning.
  const ReceiptDuplicate({required this.occurredOn, required this.amount, required this.transactionIds});

  /// Parses from JSON.
  factory ReceiptDuplicate.fromJson(Json json) => ReceiptDuplicate(
    occurredOn: json['occurred_on'] as String,
    amount: json['amount'] as String,
    transactionIds: [for (final item in json['transaction_ids'] as List<dynamic>) item as String],
  );

  /// Date of the suspected duplicate.
  final String occurredOn;

  /// Total amount of the suspected duplicate.
  final String amount;

  /// Existing matching transaction ids.
  final List<String> transactionIds;
}

/// Payload of a receipt card returned by the server.
class ReceiptPayload {
  /// Creates a payload.
  const ReceiptPayload({
    required this.shop,
    required this.kind,
    required this.occurredOn,
    required this.wallet,
    required this.lines,
    required this.groups,
    required this.discount,
    required this.fees,
    required this.total,
    this.printedTotal,
    this.duplicate,
  });

  /// Parses from JSON.
  factory ReceiptPayload.fromJson(Json json) => ReceiptPayload(
    shop: json['shop'] as String? ?? '',
    kind: json['kind'] as String? ?? 'expense',
    occurredOn: json['occurred_on'] as String,
    wallet: ReceiptRef.fromJson(json['wallet'] as Json),
    lines: [for (final item in json['lines'] as List<dynamic>) ReceiptLine.fromJson(item as Json)],
    groups: [for (final item in json['groups'] as List<dynamic>) ReceiptGroup.fromJson(item as Json)],
    discount: json['discount'] as String? ?? '0',
    fees: json['fees'] as String? ?? '0',
    total: json['total'] as String,
    printedTotal: json['printed_total'] as String?,
    duplicate: json['duplicate'] == null ? null : ReceiptDuplicate.fromJson(json['duplicate'] as Json),
  );

  /// Shop or receiver name.
  final String shop;

  /// 'expense' or 'income'.
  final String kind;

  /// Receipt date (YYYY-MM-DD).
  final String occurredOn;

  /// Selected wallet.
  final ReceiptRef wallet;

  /// Individual receipt lines.
  final List<ReceiptLine> lines;

  /// Server-computed category shares.
  final List<ReceiptGroup> groups;

  /// Total discount.
  final String discount;

  /// Total tax and fees.
  final String fees;

  /// Final total to save.
  final String total;

  /// Printed total read from the receipt, if any.
  final String? printedTotal;

  /// Suspected duplicate info, if any.
  final ReceiptDuplicate? duplicate;

  /// Builds an editable draft from this payload.
  ReceiptDraft toDraft() => ReceiptDraft(
    shop: shop,
    kind: kind,
    occurredOn: occurredOn,
    walletId: wallet.id,
    lines: List.of(lines),
    discount: discount,
    fees: fees,
    printedTotal: printedTotal,
  );
}

/// Editable receipt state used on the edit page.
class ReceiptDraft {
  /// Creates a draft.
  const ReceiptDraft({
    required this.shop,
    required this.kind,
    required this.occurredOn,
    required this.walletId,
    required this.lines,
    required this.discount,
    required this.fees,
    this.printedTotal,
  });

  /// Shop name.
  final String shop;

  /// 'expense' or 'income'.
  final String kind;

  /// Date (YYYY-MM-DD).
  final String occurredOn;

  /// Selected wallet id.
  final String walletId;

  /// Editable line items.
  final List<ReceiptLine> lines;

  /// Discount decimal text.
  final String discount;

  /// Fees decimal text.
  final String fees;

  /// Printed total decimal text, if present.
  final String? printedTotal;

  /// Returns a copy with updated fields.
  ReceiptDraft copyWith({
    String? shop,
    String? kind,
    String? occurredOn,
    String? walletId,
    List<ReceiptLine>? lines,
    String? discount,
    String? fees,
  }) => ReceiptDraft(
    shop: shop ?? this.shop,
    kind: kind ?? this.kind,
    occurredOn: occurredOn ?? this.occurredOn,
    walletId: walletId ?? this.walletId,
    lines: lines ?? this.lines,
    discount: discount ?? this.discount,
    fees: fees ?? this.fees,
    printedTotal: printedTotal,
  );

  /// Encodes as the `arguments` object for `POST /ai/actions/{id}/confirm`.
  Json toArguments() => {
    'shop': shop.trim(),
    'kind': kind,
    'occurred_on': occurredOn,
    'wallet_id': walletId,
    'lines': [for (final line in lines) line.toJson()],
    'discount': formatDecimal(parseAmount(discount)),
    'fees': formatDecimal(parseAmount(fees)),
    'printed_total': printedTotal,
  };
}

/// Kind of mismatch fix suggested to the user.
enum ReceiptFixKind {
  /// Remove tax and fees.
  removeFees,

  /// Remove discount.
  removeDiscount,

  /// Add a missing item for the shortfall.
  addItem,

  /// Increase discount by the excess.
  reduceDiscount,
}

/// Suggested action to reconcile a mismatch with the printed total.
class ReceiptFix {
  /// Creates a suggestion.
  const ReceiptFix({required this.kind, required this.diff, this.amount = 0});

  /// Fix action kind.
  final ReceiptFixKind kind;

  /// Signed difference `total - printedTotal`.
  final double diff;

  /// Positive amount for [ReceiptFixKind.addItem] or [ReceiptFixKind.reduceDiscount].
  final double amount;
}

/// Summary totals derived from a [ReceiptDraft].
class ReceiptTotals {
  /// Creates totals.
  const ReceiptTotals({
    required this.gross,
    required this.discount,
    required this.fees,
    required this.total,
    required this.printedTotal,
    required this.groupCount,
  });

  /// Sum of line prices.
  final double gross;

  /// Discount amount.
  final double discount;

  /// Tax and fees amount.
  final double fees;

  /// Computed final total (`gross + fees - discount`).
  final double total;

  /// Printed total on the receipt, or null.
  final double? printedTotal;

  /// Number of distinct category groups with positive amounts.
  final int groupCount;
}

/// Parses a plain decimal string into a finite non-negative double.
double parseAmount(String? value) {
  if (value == null || value.isEmpty) return 0;
  final parsed = double.tryParse(value);
  return parsed != null && parsed.isFinite && parsed > 0 ? parsed : 0;
}

/// Rounds a double to 2 decimal places.
double _round2(double value) => (value * 100).roundToDouble() / 100;

/// Formats a number with at most 2 decimal places and no trailing zeros.
String formatDecimal(double value) {
  final rounded = _round2(value);
  if (rounded == rounded.truncateToDouble()) return rounded.toInt().toString();
  return rounded.toStringAsFixed(2).replaceFirst(RegExp(r'\.?0+$'), '');
}

/// Computes live totals and category group count for [draft].
ReceiptTotals draftTotals(ReceiptDraft draft) {
  var gross = 0.0;
  final categories = <String>{};
  for (final line in draft.lines) {
    final amount = parseAmount(line.amount);
    if (amount > 0) {
      gross += amount;
      categories.add(line.categoryId ?? '__uncategorized__');
    }
  }
  final discount = parseAmount(draft.discount);
  final fees = parseAmount(draft.fees);
  final total = _round2(gross + fees - discount);
  final printed = draft.printedTotal != null && draft.printedTotal!.isNotEmpty ? parseAmount(draft.printedTotal) : null;
  return ReceiptTotals(gross: _round2(gross), discount: discount, fees: fees, total: total, printedTotal: printed, groupCount: categories.length);
}

const _epsilon = 0.005;

/// Evaluates mismatch rules in spec order (section 4) and returns the first
/// matching fix suggestion, or null when totals match or printedTotal is absent.
ReceiptFix? suggestFix(ReceiptTotals totals) {
  final printed = totals.printedTotal;
  if (printed == null) return null;
  final diff = _round2(totals.total - printed);
  if (diff.abs() < _epsilon) return null;
  if (totals.fees > 0 && (totals.gross - totals.discount - printed).abs() < _epsilon) {
    return ReceiptFix(kind: ReceiptFixKind.removeFees, diff: diff);
  }
  if (totals.discount > 0 && (totals.gross + totals.fees - printed).abs() < _epsilon) {
    return ReceiptFix(kind: ReceiptFixKind.removeDiscount, diff: diff);
  }
  if (printed > totals.total) {
    return ReceiptFix(kind: ReceiptFixKind.addItem, diff: diff, amount: _round2(printed - totals.total));
  }
  return ReceiptFix(kind: ReceiptFixKind.reduceDiscount, diff: diff, amount: _round2(totals.total - printed));
}

/// Applies [fix] to [draft] and returns the updated draft.
ReceiptDraft applyFix(ReceiptDraft draft, ReceiptFix fix, String defaultItemName) => switch (fix.kind) {
  ReceiptFixKind.removeFees => draft.copyWith(fees: '0'),
  ReceiptFixKind.removeDiscount => draft.copyWith(discount: '0'),
  ReceiptFixKind.addItem => draft.copyWith(
    lines: [
      ...draft.lines,
      ReceiptLine(name: defaultItemName, amount: formatDecimal(fix.amount)),
    ],
  ),
  ReceiptFixKind.reduceDiscount => draft.copyWith(discount: formatDecimal(parseAmount(draft.discount) + fix.amount)),
};
