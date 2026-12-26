/// Characters used when showing numbers.
typedef Separators = ({String group, String decimal});

const _operators = {'×': '*', 'x': '*', 'X': '*', '÷': '/', ':': '/', '−': '-', '–': '-'};
final _token = RegExp(r'\d+(?:\.\d+)?|\.\d+|[+\-*/]');
final _operator = RegExp(r'[+\-*/]');

/// Turns shown text into plain digits, dots and + - * / characters, as the API expects.
String normalize(String text, Separators separators) {
  final result = StringBuffer();
  for (final char in text.split('')) {
    if (char == separators.group || char.trim().isEmpty) continue;
    result.write(char == separators.decimal ? '.' : (_operators[char] ?? char));
  }
  return result.toString();
}

/// Computes an expression such as "45,000+20,000", rounded to cents.
///
/// Returns null when the text is not a valid expression.
double? evaluate(String text, Separators separators) {
  final source = normalize(text, separators);
  final tokens = _token.allMatches(source).map((match) => match[0]!).toList();
  if (tokens.isEmpty || tokens.join() != source) return null;
  var total = 0.0;
  double? term;
  var sign = 1;
  var operator = '';
  for (final (index, token) in tokens.indexed) {
    if (_operator.hasMatch(token)) {
      if (operator.isNotEmpty || (term == null && !(index == 0 && token == '-'))) return null;
      if (token == '+' || token == '-') {
        total += sign * (term ?? 0);
        term = null;
        sign = token == '-' ? -1 : 1;
      } else {
        operator = token;
      }
      continue;
    }
    final value = double.parse(token);
    if (term == null) {
      term = value;
    } else if (operator == '*') {
      term *= value;
    } else if (operator == '/') {
      term /= value;
    } else {
      return null;
    }
    operator = '';
  }
  if (term == null || operator.isNotEmpty) return null;
  final result = total + sign * term;
  return result.isFinite ? (result * 100).round() / 100 : null;
}

/// Reports whether the text holds a calculation and not just one number.
bool isCalculation(String text, Separators separators) {
  final source = normalize(text, separators);
  return source.length > 1 && _operator.hasMatch(source.substring(1));
}

/// Adds group separators to every number of an expression.
String groupDigits(String text, Separators separators) => normalize(text, separators)
    .replaceAll(RegExp(r'[^\d.+\-*/]'), '')
    .replaceAllMapped(RegExp(r'(\d+)(\.\d*)?'), (match) {
      final digits = match[1]!.replaceFirst(RegExp(r'^0+(?=\d)'), '').replaceAllMapped(RegExp(r'\B(?=(\d{3})+(?!\d))'), (_) => separators.group);
      final fraction = match[2];
      if (fraction == null) return digits;
      return digits + separators.decimal + fraction.substring(1, fraction.length > 3 ? 3 : fraction.length);
    })
    .replaceAll('*', '×')
    .replaceAll('/', '÷')
    .replaceAll('-', '−');

/// Writes a number the way the API expects amounts.
String toAmount(num value) => value.toStringAsFixed(2).replaceFirst(RegExp(r'\.00$'), '');

/// The largest amount of one record. The server allows the same.
const maxAmount = 999999999.0;

/// The largest balance or goal, which can be the sum of many records.
const maxBalance = 999999999999.0;

/// What was typed on the calculator keypad. Never changes; every key returns a new one.
class AmountInput {
  /// Creates an input that shows [text], which must already be grouped. Numbers above [max]
  /// cannot be typed.
  const AmountInput(this.text, this.separators, {this.max = maxAmount});

  /// Creates an input from a saved amount and the calculation it came from.
  factory AmountInput.saved(String? amount, Separators separators, {String? formula, double max = maxAmount}) {
    final source = formula ?? (amount == null ? '' : toAmount(num.parse(amount)));
    return AmountInput(source == '0' ? '' : groupDigits(source, separators), separators, max: max);
  }

  /// Longest calculation the server accepts.
  static const maxLength = 200;

  /// The shown expression.
  final String text;

  /// How numbers are written for this user.
  final Separators separators;

  /// The largest usable amount.
  final double max;

  /// The result, or null while the expression is empty or unfinished.
  double? get value => evaluate(text, separators);

  /// Whether a usable amount above zero was typed.
  bool get isPositive => (value ?? 0) > 0;

  /// Whether nothing was typed.
  bool get isEmpty => text.isEmpty;

  /// The result for the API.
  String? get amount => value == null ? null : toAmount(value!);

  /// The calculation for the API, or null for a plain number.
  String? get formula => isCalculation(text, separators) ? normalize(text, separators) : null;

  /// Whether the result, for example of 900,000,000 × 2, is above [max].
  bool get isTooLarge => (value?.abs() ?? 0) > max;

  /// Text key of what is wrong, or null when the amount can be saved.
  String? get problem {
    if (isTooLarge) return tooLarge;
    return isPositive ? null : (isEmpty || value == 0 ? 'err.amountRequired' : 'err.formula');
  }

  /// Text key that names the limit.
  String get tooLarge => max == maxAmount ? 'err.amount.OUT_OF_RANGE' : 'err.balance.OUT_OF_RANGE';

  bool get _fits => _token.allMatches(normalize(text, separators)).every((match) => (double.tryParse(match[0]!) ?? 0) <= max);

  /// Whether a key would type a number above [max].
  bool refuses(String key) => key != 'C' && key != '⌫' && !_apply(key)._fits;

  /// Applies a key: digits, a decimal separator, + − × ÷, "C", "⌫" or "=". A key that
  /// would make a number too large does nothing.
  AmountInput press(String key) => refuses(key) ? this : _apply(key);

  AmountInput _apply(String key) {
    AmountInput next(String text) => AmountInput(groupDigits(text, separators), separators, max: max);
    if (key == 'C') return next('');
    if (key == '⌫') return isEmpty ? this : next(text.substring(0, text.length - 1));
    if (key == '=') return value == null ? this : AmountInput.saved(toAmount(value!), separators, max: max);
    if (text.length + key.length > maxLength) return this;
    const signs = '+−×÷';
    final last = isEmpty ? '' : text[text.length - 1];
    if (signs.contains(key)) {
      if (isEmpty) return this;
      // A second sign replaces the first one, like on a calculator.
      return next('${signs.contains(last) ? text.substring(0, text.length - 1) : text}$key');
    }
    final number = text.split(RegExp('[$signs]')).last;
    if (key == separators.decimal) return number.isEmpty || number.contains(key) ? this : next(text + key);
    if (number.isEmpty && RegExp(r'^0+$').hasMatch(key)) return isEmpty ? this : next('${text}0');
    return next(text + key);
  }
}
