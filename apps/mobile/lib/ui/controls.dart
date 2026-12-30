import 'dart:async';

import 'package:flutter/material.dart';

import 'line_icon.dart';
import 'theme.dart';

/// How important a button is.
enum ButtonKind {
  /// Teal, for the main action of a screen.
  primary(Palette.brand, Colors.white),

  /// Pale teal, for the other actions.
  soft(Palette.soft, Palette.brand),

  /// Red, for deleting.
  danger(Palette.dangerSoft, Palette.warn),

  /// Dark teal, on the teal header.
  deep(Palette.deep, Colors.white);

  const ButtonKind(this.background, this.foreground);

  /// Fill color.
  final Color background;

  /// Text and icon color.
  final Color foreground;
}

/// A large rounded button. It ignores taps while its work is running.
class MainButton extends StatefulWidget {
  /// Creates a button. A null [onPressed] disables it.
  const MainButton(this.label, {required this.onPressed, this.kind = ButtonKind.primary, this.icon, this.height = 52, super.key});

  /// The words.
  final String label;

  /// The work. A returned future keeps the button busy until it completes.
  final FutureOr<void> Function()? onPressed;

  /// Look of the button.
  final ButtonKind kind;

  /// Optional icon before the words.
  final LineIcon? icon;

  /// Minimum height.
  final double height;

  @override
  State<MainButton> createState() => _MainButtonState();
}

class _MainButtonState extends State<MainButton> {
  bool _busy = false;

  Future<void> _press() async {
    final work = widget.onPressed!();
    if (work is! Future) return;
    setState(() => _busy = true);
    try {
      await work;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final kind = widget.kind;
    return FilledButton(
      onPressed: widget.onPressed == null || _busy ? null : _press,
      style: FilledButton.styleFrom(
        backgroundColor: kind.background,
        foregroundColor: kind.foreground,
        disabledBackgroundColor: kind == ButtonKind.primary ? const Color(0xFFE3E9E8) : kind.background.withValues(alpha: 0.5),
        disabledForegroundColor: kind == ButtonKind.primary ? Palette.muted : kind.foreground.withValues(alpha: 0.5),
        minimumSize: Size(44, widget.height),
        padding: EdgeInsets.symmetric(horizontal: widget.height < 50 ? 6 : 14),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
        textStyle: TextStyle(fontFamily: fontFamily, fontSize: widget.height < 50 ? 13.5 : 14.5, fontWeight: FontWeight.w600),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          if (widget.icon case final icon?) ...[
            Line(icon, size: 19, color: widget.onPressed == null ? Palette.muted : kind.foreground, width: 2.2),
            const SizedBox(width: 8),
          ],
          // Long labels shrink a little instead of breaking in two lines.
          Flexible(
            child: FittedBox(fit: BoxFit.scaleDown, child: Text(widget.label, maxLines: 1)),
          ),
        ],
      ),
    );
  }
}

/// A round 44 px button with one icon.
class IconAction extends StatelessWidget {
  /// Creates a button. [label] is read by screen readers.
  const IconAction(this.icon, {required this.label, required this.onPressed, this.color = Colors.white, this.size = 22, super.key});

  /// The shape.
  final LineIcon icon;

  /// What the button does.
  final String label;

  /// The work, or null when disabled.
  final VoidCallback? onPressed;

  /// Icon color.
  final Color color;

  /// Icon size.
  final double size;

  @override
  Widget build(BuildContext context) => IconButton(
    tooltip: label,
    onPressed: onPressed,
    constraints: const BoxConstraints.tightFor(width: 44, height: 44),
    icon: Line(icon, size: size, color: onPressed == null ? color.withValues(alpha: 0.4) : color),
  );
}

/// The delete button of the header.
class DeleteAction extends StatelessWidget {
  /// Creates the button.
  const DeleteAction({required this.label, required this.onPressed, super.key});

  /// What is deleted.
  final String label;

  /// The work.
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) => IconAction(LineIcon.trash, label: label, onPressed: onPressed);
}

/// One of several choices side by side.
class Segmented<T> extends StatelessWidget {
  /// Creates the row of choices. [onHeader] is the look on the teal header.
  const Segmented({required this.options, required this.value, required this.onChanged, this.onHeader = false, super.key});

  /// Values and their words.
  final List<(T, String)> options;

  /// The chosen value.
  final T value;

  /// Called with a new choice.
  final ValueChanged<T> onChanged;

  /// Dark background with a white choice.
  final bool onHeader;

  @override
  Widget build(BuildContext context) {
    final crowded = options.length >= 4;
    return Container(
      padding: EdgeInsets.all(onHeader ? (crowded ? 3 : 4) : 2),
      decoration: BoxDecoration(color: onHeader ? Palette.deep : Palette.card, borderRadius: BorderRadius.circular(onHeader ? 20 : 18)),
      child: Row(
        children: [
          for (final (option, label) in options)
            Expanded(
              child: Semantics(
                button: true,
                selected: option == value,
                child: GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: () => onChanged(option),
                  child: AnimatedContainer(
                    duration: const Duration(milliseconds: 160),
                    constraints: const BoxConstraints(minHeight: 44),
                    alignment: Alignment.center,
                    padding: EdgeInsets.symmetric(horizontal: crowded ? 3 : 6, vertical: 4),
                    decoration: BoxDecoration(
                      color: option == value ? (onHeader ? Colors.white : Palette.brand) : Colors.transparent,
                      borderRadius: BorderRadius.circular(16),
                    ),
                    child: Text(
                      label,
                      maxLines: 2,
                      textAlign: TextAlign.center,
                      softWrap: true,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: crowded ? 12 : 13.5,
                        height: 1.15,
                        fontWeight: option == value ? FontWeight.w600 : FontWeight.w500,
                        color: onHeader == (option == value) ? (onHeader ? Palette.brand : Palette.ink) : Colors.white,
                      ),
                    ),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
  }
}

/// A rounded choice that can be on or off, used in grids.
class ChoiceChipBox extends StatelessWidget {
  /// Creates the choice.
  const ChoiceChipBox({required this.selected, required this.onTap, required this.child, this.height = 46, this.pale = false, super.key});

  /// Whether it is on.
  final bool selected;

  /// Called when tapped.
  final VoidCallback onTap;

  /// Text or icons.
  final Widget child;

  /// Minimum height.
  final double height;

  /// Uses the pale color for the selected state, so icons stay readable.
  final bool pale;

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    selected: selected,
    child: Material(
      color: selected ? (pale ? Palette.soft : Palette.brand) : Palette.card,
      borderRadius: BorderRadius.circular(18),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Container(
          constraints: BoxConstraints(minHeight: height),
          alignment: Alignment.center,
          padding: const EdgeInsets.symmetric(horizontal: 4),
          child: DefaultTextStyle.merge(
            style: TextStyle(
              fontSize: 14,
              color: selected && !pale ? Colors.white : Palette.ink,
              fontWeight: selected ? FontWeight.w600 : FontWeight.w500,
            ),
            child: child,
          ),
        ),
      ),
    ),
  );
}

/// A bar that shows the share of a whole.
class ProgressBar extends StatelessWidget {
  /// Creates a bar. [value] is between 0 and 1.
  const ProgressBar(this.value, {this.color = Palette.brand, this.track = Palette.track, this.height = 10, super.key});

  /// Filled part.
  final double value;

  /// Color of the filled part.
  final Color color;

  /// Color behind it.
  final Color track;

  /// Thickness.
  final double height;

  @override
  Widget build(BuildContext context) => ClipRRect(
    borderRadius: BorderRadius.circular(height),
    child: ColoredBox(
      color: track,
      child: SizedBox(
        height: height,
        width: double.infinity,
        child: FractionallySizedBox(
          alignment: Alignment.centerLeft,
          widthFactor: value.isFinite ? value.clamp(0, 1).toDouble() : 0,
          child: DecoratedBox(
            decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(height)),
          ),
        ),
      ),
    ),
  );
}

/// A switch in the app's colors.
class Toggle extends StatelessWidget {
  /// Creates a switch. A null [onChanged] disables it.
  const Toggle({required this.value, required this.onChanged, super.key});

  /// Whether it is on.
  final bool value;

  /// Called with the new state.
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) => Switch(
    value: value,
    onChanged: onChanged,
    thumbColor: const WidgetStatePropertyAll(Colors.white),
    trackOutlineColor: const WidgetStatePropertyAll(Colors.transparent),
    trackColor: WidgetStateProperty.resolveWith((states) => states.contains(WidgetState.selected) ? Palette.brand : Palette.switchOff),
    thumbIcon: const WidgetStatePropertyAll(Icon(null)),
  );
}
