import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/data.dart';
import 'controls.dart';
import 'layout.dart';
import 'line_icon.dart';
import 'theme.dart';

/// Opens a white panel from the bottom of the screen.
Future<T?> showSheet<T>(BuildContext context, {required String title, required WidgetBuilder builder, List<Widget> actions = const []}) =>
    showModalBottomSheet<T>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      barrierColor: const Color(0x80101B1A),
      builder: (context) => Padding(
        padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
        child: SafeArea(
          top: false,
          minimum: const EdgeInsets.only(bottom: 24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 14, 10, 4),
                child: Row(
                  children: [
                    Expanded(
                      child: Semantics(header: true, child: Text(title, style: Styles.title)),
                    ),
                    ...actions,
                    IconAction(
                      LineIcon.x,
                      label: MaterialLocalizations.of(context).closeButtonTooltip,
                      color: Palette.ink,
                      onPressed: () => Navigator.pop(context),
                    ),
                  ],
                ),
              ),
              Flexible(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.symmetric(horizontal: 20),
                  child: Builder(builder: builder),
                ),
              ),
            ],
          ),
        ),
      ),
    );

/// Asks before something that is hard to take back. Returns true when the user agrees.
///
/// With a [word] the user must type it first.
Future<bool> askSure(
  BuildContext context, {
  required String title,
  required String yes,
  String? text,
  String? no,
  String? word,
  bool danger = true,
}) async =>
    await showSheet<bool>(
      context,
      title: title,
      builder: (context) => _Question(text: text, yes: yes, no: no, word: word, danger: danger),
    ) ??
    false;

class _Question extends ConsumerStatefulWidget {
  const _Question({required this.text, required this.yes, required this.no, required this.word, required this.danger});

  final String? text;
  final String yes;
  final String? no;
  final String? word;
  final bool danger;

  @override
  ConsumerState<_Question> createState() => _QuestionState();
}

class _QuestionState extends ConsumerState<_Question> {
  String _typed = '';

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final word = widget.word;
    final ready = word == null || _typed.trim().toUpperCase() == word.toUpperCase();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (widget.text case final text?) Text(text, style: Styles.label),
        if (word != null) ...[
          const SizedBox(height: 14),
          TextBox(label: l.t('settings.wipeType', {'word': word}), autofocus: true, onChanged: (text) => setState(() => _typed = text)),
        ],
        const SizedBox(height: 18),
        ButtonRow(
          children: [
            MainButton(widget.no ?? l.t('common.cancel'), kind: ButtonKind.soft, onPressed: () => Navigator.pop(context, false)),
            MainButton(
              widget.yes,
              kind: widget.danger ? ButtonKind.danger : ButtonKind.primary,
              onPressed: ready ? () => Navigator.pop(context, true) : null,
            ),
          ],
        ),
      ],
    );
  }
}

/// One line of text with its label above.
class TextBox extends StatelessWidget {
  /// Creates the field.
  const TextBox({this.label, this.controller, this.hint, this.onChanged, this.autofocus = false, this.maxLength, this.keyboard, super.key});

  /// What to type.
  final String? label;

  /// Holds the text.
  final TextEditingController? controller;

  /// Example shown while empty.
  final String? hint;

  /// Called with every change.
  final ValueChanged<String>? onChanged;

  /// Opens the keyboard at once.
  final bool autofocus;

  /// Longest text allowed.
  final int? maxLength;

  /// Kind of keyboard.
  final TextInputType? keyboard;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      if (label case final label?)
        Padding(
          padding: const EdgeInsets.only(bottom: 6),
          child: ExcludeSemantics(child: Text(label, style: Styles.label)),
        ),
      Semantics(
        label: label,
        child: TextField(
          controller: controller,
          onChanged: onChanged,
          autofocus: autofocus,
          maxLength: maxLength,
          keyboardType: keyboard,
          textCapitalization: keyboard == null ? TextCapitalization.sentences : TextCapitalization.none,
          style: Styles.body.copyWith(fontSize: 14.5),
          decoration: InputDecoration(
            hintText: hint,
            hintStyle: Styles.label.copyWith(fontSize: 14.5),
            counterText: '',
            filled: true,
            fillColor: Palette.card,
            contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(18), borderSide: BorderSide.none),
            focusedBorder: OutlineInputBorder(
              borderRadius: BorderRadius.circular(18),
              borderSide: const BorderSide(color: Palette.brand, width: 2),
            ),
          ),
        ),
      ),
    ],
  );
}
