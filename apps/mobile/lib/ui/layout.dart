import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/data.dart';
import '../core/session.dart';
import 'controls.dart';
import 'line_icon.dart';
import 'theme.dart';

/// Opens a screen.
Future<T?> openPage<T>(BuildContext context, Widget page) => Navigator.of(context).push<T>(MaterialPageRoute(builder: (_) => page));

/// How a screen is left.
enum Leave {
  /// A first-level tab.
  none,

  /// An arrow, for screens that show something.
  back,

  /// A cross, for forms.
  close,
}

/// A small rounded label.
class Pill extends StatelessWidget {
  /// Creates the label. [warn] makes it orange.
  const Pill(this.text, {this.warn = false, super.key})
    : _size = 11.5,
      _padding = const EdgeInsets.symmetric(horizontal: 9, vertical: 2),
      _radius = const BorderRadius.all(Radius.circular(10));

  /// Creates the smallest label, for standing behind a name.
  const Pill.tiny(this.text, {super.key})
    : warn = false,
      _size = 9.5,
      _padding = const EdgeInsets.symmetric(horizontal: 6, vertical: 1.5),
      _radius = const BorderRadius.all(Radius.circular(8));

  /// Creates the smallest label, for the top right corner of a box that clips its content.
  const Pill.corner(this.text, {super.key})
    : warn = false,
      _size = 9,
      _padding = const EdgeInsets.fromLTRB(8, 2, 12, 2),
      _radius = const BorderRadius.only(bottomLeft: Radius.circular(10));

  /// The words.
  final String text;

  /// Orange instead of teal.
  final bool warn;

  final double _size;
  final EdgeInsets _padding;
  final BorderRadius _radius;

  @override
  Widget build(BuildContext context) => Container(
    padding: _padding,
    decoration: BoxDecoration(color: warn ? Palette.dangerSoft : Palette.soft, borderRadius: _radius),
    child: Text(
      text,
      style: TextStyle(fontSize: _size, fontWeight: FontWeight.w600, color: warn ? Palette.warn : Palette.brand),
    ),
  );
}

/// Height of the tab bar without the space below it.
const tabBarHeight = 62.0;

/// Least space below the tab bar.
const tabBarGap = 6.0;

/// A screen with a teal header and a white sheet below it.
class SheetPage extends ConsumerWidget {
  /// Creates a screen. [children] scroll inside the sheet; [body] replaces them when given.
  const SheetPage({
    this.title,
    this.badge,
    this.titleBar,
    this.leave = Leave.back,
    this.actions = const [],
    this.header,
    this.children = const [],
    this.body,
    this.bottom,
    this.controller,
    this.floating,
    this.tight = false,
    super.key,
  });

  /// Name of the screen.
  final String? title;

  /// Tiny label behind the title.
  final String? badge;

  /// Replaces the whole title row.
  final Widget? titleBar;

  /// How the screen is left.
  final Leave leave;

  /// Buttons at the right of the title.
  final List<Widget> actions;

  /// Content below the title, in white on teal.
  final Widget? header;

  /// Content of the sheet.
  final List<Widget> children;

  /// Custom content of the sheet.
  final Widget? body;

  /// Buttons fixed at the bottom.
  final Widget? bottom;

  /// Scroll position of [children].
  final ScrollController? controller;

  /// The floating button.
  final Widget? floating;

  /// Leaves less space around [children], for forms that must fit without scrolling.
  final bool tight;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final words = MaterialLocalizations.of(context);
    // Screens without the tab bar lift the button, so it stands where the thumb knows it.
    final lift = leave == Leave.none ? 0.0 : tabBarHeight + max(0, tabBarGap - MediaQuery.viewPaddingOf(context).bottom);
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: lightStatusBar,
      child: Scaffold(
        backgroundColor: Palette.brand,
        floatingActionButton: floating == null
            ? null
            : Padding(
                padding: EdgeInsets.only(bottom: lift),
                child: floating,
              ),
        body: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SafeArea(
              bottom: false,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(20, 4, 14, 0),
                child:
                    titleBar ??
                    SizedBox(
                      height: 52,
                      child: Row(
                        children: [
                          if (leave != Leave.none)
                            Transform.translate(
                              offset: const Offset(-12, 0),
                              child: IconAction(
                                leave == Leave.back ? LineIcon.chevronLeft : LineIcon.x,
                                label: leave == Leave.back ? words.backButtonTooltip : words.closeButtonTooltip,
                                onPressed: () => Navigator.maybePop(context),
                              ),
                            ),
                          Expanded(
                            child: Transform.translate(
                              offset: Offset(leave == Leave.none ? 0 : -8, 0),
                              child: Semantics(
                                header: true,
                                child: Row(
                                  children: [
                                    Flexible(
                                      child: Text(
                                        title ?? '',
                                        maxLines: 1,
                                        overflow: TextOverflow.ellipsis,
                                        style: (leave == Leave.none ? Styles.title.copyWith(fontSize: 19) : Styles.title).copyWith(
                                          color: Colors.white,
                                        ),
                                      ),
                                    ),
                                    if (badge case final badge?) Padding(padding: const EdgeInsets.only(left: 8), child: Pill.tiny(badge)),
                                  ],
                                ),
                              ),
                            ),
                          ),
                          ...actions,
                        ],
                      ),
                    ),
              ),
            ),
            if (header case final header?)
              Padding(
                padding: const EdgeInsets.fromLTRB(20, 2, 20, 0),
                child: DefaultTextStyle.merge(
                  style: const TextStyle(color: Colors.white),
                  child: header,
                ),
              ),
            const SizedBox(height: 14),
            Expanded(
              child: ClipRRect(
                borderRadius: const BorderRadius.vertical(top: Radius.circular(32)),
                child: ColoredBox(
                  color: Colors.white,
                  child: Column(
                    children: [
                      Expanded(
                        child:
                            body ??
                            ListView(
                              controller: controller,
                              keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
                              padding: tight
                                  ? const EdgeInsets.fromLTRB(20, 14, 20, 0)
                                  : EdgeInsets.fromLTRB(20, 18, 20, floating == null ? 24 : 96 + lift),
                              children: [const OfflineBanner(), ...children],
                            ),
                      ),
                      if (bottom case final bottom?)
                        SafeArea(
                          top: false,
                          minimum: EdgeInsets.fromLTRB(20, 10, 20, tight ? 16 : 24),
                          child: SizedBox(width: double.infinity, child: bottom),
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// A red banner while the server cannot be reached.
class OfflineBanner extends ConsumerWidget {
  /// Creates the banner. It takes no space while online.
  const OfflineBanner({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (!ref.watch(offlineProvider)) return const SizedBox.shrink();
    final l = ref.watch(l10nProvider);
    final savedAt = ref.watch(cacheProvider).savedAt;
    return Container(
      margin: const EdgeInsets.only(bottom: 18),
      padding: const EdgeInsets.fromLTRB(16, 10, 10, 10),
      decoration: BoxDecoration(color: Palette.error, borderRadius: BorderRadius.circular(24)),
      child: Row(
        children: [
          const Line(LineIcon.wifiOff, color: Colors.white),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(l.t('net.offline'), style: Styles.section.copyWith(color: Colors.white)),
                if (savedAt != null) Text(l.t('net.asOf', {'time': l.time(savedAt)}), style: Styles.small.copyWith(color: Colors.white)),
              ],
            ),
          ),
          TextButton(
            onPressed: ref.read(revisionProvider.notifier).bump,
            style: TextButton.styleFrom(
              backgroundColor: Colors.white,
              foregroundColor: Palette.error,
              minimumSize: const Size(44, 44),
              shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
            ),
            child: Text(l.t('common.retry')),
          ),
        ],
      ),
    );
  }
}

/// Shows data, a placeholder while it loads, or a way to try again.
class Load<T> extends ConsumerWidget {
  /// Creates the view of [value]. [heights] are the sizes of the placeholder blocks.
  const Load(this.value, {required this.builder, this.heights = const [120, 240], super.key});

  /// What is loading.
  final AsyncValue<T> value;

  /// Draws the data.
  final Widget Function(T data) builder;

  /// Heights of the placeholder blocks.
  final List<double> heights;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (value.hasValue) return builder(value.requireValue);
    if (value.hasError) {
      final l = ref.watch(l10nProvider);
      return Empty(
        l.t('net.loadFailed'),
        child: MainButton(l.t('common.retry'), kind: ButtonKind.soft, onPressed: ref.read(revisionProvider.notifier).bump),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final height in heights)
          Container(
            height: height,
            margin: const EdgeInsets.only(bottom: 16),
            decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(24)),
          ),
      ],
    );
  }
}

/// Words for a list without content.
class Empty extends StatelessWidget {
  /// Creates the message, with an optional button below.
  const Empty(this.text, {this.child, super.key});

  /// The words.
  final String text;

  /// The button.
  final Widget? child;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 36, horizontal: 16),
    child: Column(
      children: [
        Text(text, textAlign: TextAlign.center, style: Styles.label),
        if (child case final child?) ...[const SizedBox(height: 16), child],
      ],
    ),
  );
}

/// A pale rounded box around rows.
class CardBox extends StatelessWidget {
  /// Creates the box.
  const CardBox({required this.children, this.padding = const EdgeInsets.symmetric(horizontal: 16, vertical: 6), super.key});

  /// The rows.
  final List<Widget> children;

  /// Space around the rows.
  final EdgeInsets padding;

  @override
  Widget build(BuildContext context) => Material(
    color: Palette.card,
    borderRadius: BorderRadius.circular(24),
    clipBehavior: Clip.antiAlias,
    child: Padding(
      padding: padding,
      child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: children),
    ),
  );
}

/// The title of a part of a screen. [onTap] adds an arrow; [icon] draws a soft rounded badge before the text.
class SectionTitle extends StatelessWidget {
  /// Creates the title.
  const SectionTitle(this.text, {this.icon, this.onTap, this.trailing, super.key});

  /// The words.
  final String text;

  /// Optional icon shown in a soft teal rounded square before [text].
  final LineIcon? icon;

  /// Opens the screen behind the part.
  final VoidCallback? onTap;

  /// Shown at the right.
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    borderRadius: BorderRadius.circular(12),
    child: ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 44),
      child: Row(
        children: [
          if (icon case final icon?) ...[
            Container(
              width: 28,
              height: 28,
              alignment: Alignment.center,
              decoration: BoxDecoration(color: Palette.soft, borderRadius: BorderRadius.circular(8)),
              child: Line(icon, size: 16, color: Palette.brand),
            ),
            const SizedBox(width: 10),
          ],
          Expanded(
            child: Semantics(header: true, child: Text(text, style: Styles.heading)),
          ),
          ?trailing,
          if (onTap != null) const Line(LineIcon.chevronRight, size: 20, color: Palette.muted),
        ],
      ),
    ),
  );
}

/// A line with an icon, a title, a detail and an amount.
class ListRow extends StatelessWidget {
  /// Creates the line.
  const ListRow({
    required this.leading,
    required this.title,
    this.detail,
    this.detailIcon,
    this.below,
    this.amount,
    this.amountColor,
    this.trailing,
    this.titleLines = 1,
    this.onTap,
    this.onLongPress,
    super.key,
  });

  /// Icon at the left.
  final Widget leading;

  /// First line.
  final String title;

  /// Second line.
  final String? detail;

  /// Small icon before the detail.
  final Widget? detailIcon;

  /// Replaces the second line.
  final Widget? below;

  /// Text at the right.
  final String? amount;

  /// Color of the amount.
  final Color? amountColor;

  /// Button after the amount.
  final Widget? trailing;

  /// How many lines a long title may take.
  final int titleLines;

  /// Opens the record.
  final VoidCallback? onTap;

  /// Starts selecting.
  final VoidCallback? onLongPress;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    onLongPress: onLongPress,
    borderRadius: BorderRadius.circular(16),
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: 9),
      child: Row(
        children: [
          leading,
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(title, maxLines: titleLines, overflow: TextOverflow.ellipsis, style: Styles.body),
                if (below case final below?)
                  below
                else if (detail case final detail? when detail.isNotEmpty)
                  Row(
                    children: [
                      if (detailIcon case final icon?) ...[icon, const SizedBox(width: 5)],
                      Flexible(
                        child: Text(detail, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.small),
                      ),
                    ],
                  ),
              ],
            ),
          ),
          if (amount case final amount?) ...[
            const SizedBox(width: 10),
            // A very long amount shrinks instead of pushing the title away.
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 170),
              child: FittedBox(
                fit: BoxFit.scaleDown,
                child: Text(amount, style: Styles.amount(amount, Styles.body).copyWith(color: amountColor)),
              ),
            ),
          ],
          ?trailing,
        ],
      ),
    ),
  );
}

/// A label with a value; [onTap] adds an arrow.
class FieldRow extends StatelessWidget {
  /// Creates the row.
  const FieldRow(this.label, {this.value, this.leading, this.icon, this.valueColor, this.onTap, this.muted = true, super.key});

  /// What the value is.
  final String label;

  /// The value.
  final String? value;

  /// Icon before the value.
  final Widget? leading;

  /// Icon before the label.
  final LineIcon? icon;

  /// Color of the value.
  final Color? valueColor;

  /// Opens the choice.
  final VoidCallback? onTap;

  /// Whether the label is gray.
  final bool muted;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    child: ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 52),
      child: Row(
        children: [
          if (icon case final icon?) ...[Line(icon, size: 21, color: Palette.brand), const SizedBox(width: 12)],
          Text(label, style: muted ? Styles.label : Styles.body),
          const SizedBox(width: 12),
          Expanded(
            child: Row(
              mainAxisAlignment: MainAxisAlignment.end,
              children: [
                if (leading case final leading?) ...[leading, const SizedBox(width: 10)],
                if (value case final value?)
                  Flexible(
                    child: Text(
                      value,
                      maxLines: 2,
                      textAlign: TextAlign.right,
                      overflow: TextOverflow.ellipsis,
                      style: muted ? Styles.strong.copyWith(color: valueColor) : Styles.label,
                    ),
                  ),
              ],
            ),
          ),
          if (onTap != null)
            const Padding(
              padding: EdgeInsets.only(left: 10),
              child: Line(LineIcon.chevronRight, size: 19, color: Palette.muted),
            ),
        ],
      ),
    ),
  );
}

/// A label with a switch.
class SwitchRow extends StatelessWidget {
  /// Creates the row. A null [onChanged] disables the switch.
  const SwitchRow(this.label, {required this.value, required this.onChanged, super.key});

  /// The words.
  final String label;

  /// Whether it is on.
  final bool value;

  /// Called with the new state.
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) => MergeSemantics(
    child: InkWell(
      onTap: onChanged == null ? null : () => onChanged!(!value),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 46),
        child: Row(
          children: [
            Expanded(child: Text(label, style: Styles.body)),
            Toggle(value: value, onChanged: onChanged),
          ],
        ),
      ),
    ),
  );
}

/// The big number of a header with its label.
class HeaderFigure extends StatelessWidget {
  /// Creates the figure. [onTap] adds a pencil, or an arrow when it [opens] a screen.
  const HeaderFigure(this.label, this.value, {this.onTap, this.opens = false, super.key});

  /// What the number is.
  final String label;

  /// The number.
  final String value;

  /// Edits the number or opens what is behind it.
  final VoidCallback? onTap;

  /// Whether a tap opens another screen.
  final bool opens;

  @override
  Widget build(BuildContext context) => Semantics(
    button: onTap != null,
    child: InkWell(
      onTap: onTap,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(label, style: const TextStyle(fontSize: 13.5)),
              if (opens)
                const Padding(
                  padding: EdgeInsets.only(left: 4),
                  child: Line(LineIcon.chevronRight, size: 15, color: Colors.white),
                ),
            ],
          ),
          Row(
            children: [
              Flexible(
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  alignment: Alignment.centerLeft,
                  child: Text(value, style: Styles.hero),
                ),
              ),
              if (onTap != null && !opens)
                const Padding(
                  padding: EdgeInsets.only(left: 10),
                  child: Line(LineIcon.pencil, size: 18, color: Colors.white),
                ),
            ],
          ),
        ],
      ),
    ),
  );
}

/// Two smaller figures side by side in a header.
class HeaderPair extends StatelessWidget {
  /// Creates the pair of labels and values.
  const HeaderPair(this.first, this.second, {this.size = 17, super.key});

  /// Left figure.
  final (String, String) first;

  /// Right figure.
  final (String, String) second;

  /// Size of the values.
  final double size;

  @override
  Widget build(BuildContext context) => Row(
    children: [
      for (final (label, value) in [first, second])
        Expanded(
          child: Padding(
            padding: const EdgeInsets.only(right: 14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(label, style: const TextStyle(fontSize: 12.5)),
                FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Text(
                    value,
                    style: TextStyle(fontSize: size, fontWeight: FontWeight.w600),
                  ),
                ),
              ],
            ),
          ),
        ),
    ],
  );
}

/// Buttons of a form side by side. [flex] sets their widths.
class ButtonRow extends StatelessWidget {
  /// Creates the row.
  const ButtonRow({required this.children, this.flex = const [], super.key});

  /// The buttons.
  final List<Widget> children;

  /// Relative widths, 1 when missing.
  final List<int> flex;

  @override
  Widget build(BuildContext context) => Row(
    children: [
      for (final (index, child) in children.indexed) ...[
        if (index > 0) const SizedBox(width: 10),
        Expanded(flex: flex.elementAtOrNull(index) ?? 1, child: child),
      ],
    ],
  );
}

/// A search field in the title row, white on teal.
class HeaderSearch extends StatelessWidget {
  /// Creates the field.
  const HeaderSearch({
    required this.controller,
    required this.hint,
    required this.onChanged,
    required this.onClose,
    required this.closeLabel,
    this.autofocus = true,
    super.key,
  });

  /// Holds the words.
  final TextEditingController controller;

  /// What can be searched.
  final String hint;

  /// Called with every change.
  final ValueChanged<String> onChanged;

  /// Ends the search.
  final VoidCallback onClose;

  /// Name of the closing button.
  final String closeLabel;

  /// Opens the keyboard at once.
  final bool autofocus;

  @override
  Widget build(BuildContext context) => Container(
    height: 46,
    padding: const EdgeInsets.only(left: 14),
    decoration: BoxDecoration(color: Palette.deep, borderRadius: BorderRadius.circular(18)),
    child: Row(
      children: [
        const Line(LineIcon.search, size: 18, color: Colors.white),
        const SizedBox(width: 10),
        Expanded(
          child: TextField(
            controller: controller,
            autofocus: autofocus,
            onChanged: onChanged,
            textInputAction: TextInputAction.search,
            cursorColor: Colors.white,
            style: Styles.body.copyWith(color: Colors.white),
            decoration: InputDecoration.collapsed(
              hintText: hint,
              hintStyle: Styles.body.copyWith(color: Colors.white70),
            ),
          ),
        ),
        IconAction(LineIcon.x, label: closeLabel, size: 18, onPressed: onClose),
      ],
    ),
  );
}
