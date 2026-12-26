import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/data.dart';
import '../core/formula.dart';
import '../core/l10n.dart';
import 'controls.dart';
import 'layout.dart';
import 'line_icon.dart';
import 'sheet.dart';
import 'theme.dart';
import 'toast.dart';

const _wholeCurrencies = {'VND', 'JPY', 'KRW'};

/// A calculator keypad.
class Keypad extends ConsumerWidget {
  /// Creates a keypad that changes [input].
  const Keypad({required this.input, required this.onChanged, required this.currency, this.keyHeight = 56, super.key});

  /// What was typed so far.
  final AmountInput input;

  /// Called with the result of every key.
  final ValueChanged<AmountInput> onChanged;

  /// Decides between a "000" key and a decimal key.
  final String currency;

  /// Height of one key.
  final double keyHeight;

  static const _gap = 6.0;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final last = _wholeCurrencies.contains(currency) ? '000' : input.separators.decimal;
    Widget row(List<String> keys) => SizedBox(
      height: keyHeight,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          for (final (index, key) in keys.indexed) ...[if (index > 0) const SizedBox(width: _gap), Expanded(child: _key(context, ref, key))],
        ],
      ),
    );
    return Column(
      children: [
        for (final keys in const [
          ['C', '÷', '×', '⌫'],
          ['7', '8', '9', '−'],
          ['4', '5', '6', '+'],
        ]) ...[row(keys), const SizedBox(height: _gap)],
        SizedBox(
          height: keyHeight * 2 + _gap,
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Expanded(
                flex: 3,
                child: Column(
                  children: [
                    row(const ['1', '2', '3']),
                    const SizedBox(height: _gap),
                    row(['0', '00', last]),
                  ],
                ),
              ),
              const SizedBox(width: _gap),
              Expanded(child: _key(context, ref, '=')),
            ],
          ),
        ),
      ],
    );
  }

  Widget _key(BuildContext context, WidgetRef ref, String key) {
    final equals = key == '=';
    final digit = RegExp(r'^[\d.,]+$').hasMatch(key);
    void press() {
      HapticFeedback.selectionClick();
      if (input.refuses(key)) ref.read(toastProvider.notifier).error(ref.read(l10nProvider).t(input.tooLarge));
      onChanged(input.press(key));
    }

    return Material(
      color: equals ? Palette.brand : (digit ? Palette.card : Palette.soft),
      borderRadius: BorderRadius.circular(18),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: press,
        onLongPress: key == '⌫' ? () => onChanged(input.press('C')) : null,
        child: Center(
          child: key == '⌫'
              ? Semantics(label: MaterialLocalizations.of(context).deleteButtonTooltip, child: const Line(LineIcon.delete, size: 23))
              : Text(
                  key,
                  style: TextStyle(
                    fontSize: equals ? 28 : 22,
                    fontWeight: FontWeight.w500,
                    color: equals ? Colors.white : (digit || key == 'C' ? Palette.ink : Palette.brand),
                  ),
                ),
        ),
      ),
    );
  }
}

/// The typed calculation above its result, aligned to the right.
class AmountDisplay extends StatelessWidget {
  /// Creates the display.
  const AmountDisplay(this.input, {required this.l, this.size = 36, this.color = Colors.white, super.key});

  /// What was typed.
  final AmountInput input;

  /// Formats of the user.
  final L10n l;

  /// Size of the result.
  final double size;

  /// Color of the result.
  final Color color;

  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(
          height: 24,
          child: FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerRight,
            child: Text(
              isCalculation(input.text, input.separators) ? input.text : '',
              style: TextStyle(fontSize: 16, color: color.withValues(alpha: 0.85)),
            ),
          ),
        ),
        SizedBox(
          height: size * 1.25,
          child: FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerRight,
            // An unfinished calculation keeps showing what was typed instead of a wrong result.
            child: Text(
              input.value == null && !input.isEmpty ? input.text : l.money(input.value ?? 0),
              style: TextStyle(fontSize: size, fontWeight: FontWeight.w600, letterSpacing: -0.8, color: color),
            ),
          ),
        ),
      ],
    ),
  );
}

/// Asks for an amount with the calculator. Returns null when closed.
///
/// [optional] also accepts nothing typed.
Future<AmountInput?> askAmount(BuildContext context, {required String title, required AmountInput initial, bool optional = false}) => showSheet(
  context,
  title: title,
  builder: (context) => _AmountSheet(initial: initial, optional: optional),
);

class _AmountSheet extends ConsumerStatefulWidget {
  const _AmountSheet({required this.initial, required this.optional});

  final AmountInput initial;
  final bool optional;

  @override
  ConsumerState<_AmountSheet> createState() => _AmountSheetState();
}

class _AmountSheetState extends ConsumerState<_AmountSheet> {
  late AmountInput _input = widget.initial;

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final ready = _input.value != null && _input.value! >= 0 && !_input.isTooLarge || widget.optional && _input.isEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        AmountDisplay(_input, l: l, size: 32, color: Palette.ink),
        const SizedBox(height: 12),
        Keypad(input: _input, onChanged: (input) => setState(() => _input = input), currency: l.currency, keyHeight: 50),
        const SizedBox(height: 12),
        MainButton(l.t('common.done'), onPressed: ready ? () => Navigator.pop(context, _input) : null),
      ],
    );
  }
}

/// The main amount of a form, shown in the header and changed with the calculator.
class AmountHeader extends StatefulWidget {
  /// Creates the header figure. [autoOpen] shows the calculator at once.
  const AmountHeader({
    required this.label,
    required this.input,
    required this.l,
    required this.onChanged,
    this.optional = false,
    this.autoOpen = false,
    super.key,
  });

  /// What the amount is.
  final String label;

  /// The amount.
  final AmountInput input;

  /// Formats of the user.
  final L10n l;

  /// Called with a new amount.
  final ValueChanged<AmountInput> onChanged;

  /// Whether nothing is a valid amount.
  final bool optional;

  /// Whether the calculator opens with the form, for forms that are mostly about the amount.
  final bool autoOpen;

  @override
  State<AmountHeader> createState() => _AmountHeaderState();
}

class _AmountHeaderState extends State<AmountHeader> {
  @override
  void initState() {
    super.initState();
    if (!widget.autoOpen) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _edit();
    });
  }

  Future<void> _edit() => editAmount(context, title: widget.label, input: widget.input, onChanged: widget.onChanged, optional: widget.optional);

  @override
  Widget build(BuildContext context) => HeaderFigure(widget.label, widget.l.money(widget.input.value ?? 0), onTap: _edit);
}

/// An optional amount that looks like a text field and opens the calculator.
class AmountBox extends StatelessWidget {
  /// Creates the field. [empty] stands for no amount.
  const AmountBox({required this.label, required this.empty, required this.input, required this.l, required this.onChanged, super.key});

  /// What the amount is.
  final String label;

  /// Words shown without an amount.
  final String empty;

  /// The amount.
  final AmountInput input;

  /// Formats of the user.
  final L10n l;

  /// Called with a new amount.
  final ValueChanged<AmountInput> onChanged;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(label, style: Styles.label),
        const SizedBox(height: 6),
        Material(
          color: Palette.card,
          borderRadius: BorderRadius.circular(18),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: () => editAmount(context, title: label, input: input, optional: true, onChanged: onChanged),
            child: Container(
              height: 46,
              alignment: Alignment.centerLeft,
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Text(
                input.isPositive ? l.money(input.value!) : empty,
                style: (input.isPositive ? Styles.body : Styles.label).copyWith(fontSize: 14.5),
              ),
            ),
          ),
        ),
      ],
    ),
  );
}

/// Opens the calculator and reports a changed amount.
Future<void> editAmount(
  BuildContext context, {
  required String title,
  required AmountInput input,
  required ValueChanged<AmountInput> onChanged,
  bool optional = false,
}) async {
  final next = await askAmount(context, title: title, initial: input, optional: optional);
  if (next != null && context.mounted) onChanged(next);
}
