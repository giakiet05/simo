import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'line_icon.dart';
import 'theme.dart';

/// A short message at the bottom of the screen.
class Toast {
  /// Creates a message. [action] adds one button.
  const Toast(this.text, {this.isError = false, this.action});

  /// The words.
  final String text;

  /// Red instead of black.
  final bool isError;

  /// Label and work of the button.
  final ({String label, VoidCallback run})? action;
}

/// Shows one toast at a time.
class Toasts extends Notifier<Toast?> {
  Timer? _timer;

  @override
  Toast? build() {
    ref.onDispose(() => _timer?.cancel());
    return null;
  }

  /// Shows a toast for three seconds.
  void show(Toast toast) {
    state = toast;
    _timer?.cancel();
    _timer = Timer(const Duration(seconds: 3), hide);
  }

  /// Shows an error.
  void error(String text) => show(Toast(text, isError: true));

  /// Removes the toast.
  void hide() => state = null;
}

/// Provides the toasts.
final toastProvider = NotifierProvider<Toasts, Toast?>(Toasts.new);

/// Draws the current toast above every screen and sheet.
class ToastHost extends ConsumerWidget {
  /// Creates the host around the app.
  const ToastHost({required this.child, super.key});

  /// The app.
  final Widget child;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final toast = ref.watch(toastProvider);
    final insets = MediaQuery.viewInsetsOf(context).bottom + MediaQuery.viewPaddingOf(context).bottom;
    return Stack(
      children: [
        child,
        Positioned(
          left: 16,
          right: 16,
          bottom: insets + 92,
          child: AnimatedSwitcher(
            duration: const Duration(milliseconds: 200),
            child: toast == null ? const SizedBox.shrink() : _ToastView(toast, key: ObjectKey(toast)),
          ),
        ),
      ],
    );
  }
}

class _ToastView extends ConsumerWidget {
  const _ToastView(this.toast, {super.key});

  final Toast toast;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final action = toast.action;
    return Semantics(
      liveRegion: true,
      container: true,
      child: Dismissible(
        key: ObjectKey(toast),
        onDismissed: (_) => ref.read(toastProvider.notifier).hide(),
        child: Material(
          color: toast.isError ? Palette.error : Palette.ink,
          borderRadius: BorderRadius.circular(18),
          elevation: 6,
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 56),
            child: Padding(
              padding: const EdgeInsets.only(left: 16, right: 6),
              child: Row(
                children: [
                  Line(toast.isError ? LineIcon.circleAlert : LineIcon.check, color: toast.isError ? Colors.white : Palette.mint, size: 20),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Padding(
                      padding: const EdgeInsets.symmetric(vertical: 12),
                      child: Text(
                        toast.text,
                        style: const TextStyle(color: Colors.white, fontWeight: FontWeight.w500),
                      ),
                    ),
                  ),
                  if (action != null)
                    TextButton(
                      onPressed: () {
                        ref.read(toastProvider.notifier).hide();
                        action.run();
                      },
                      style: TextButton.styleFrom(foregroundColor: Palette.mint, minimumSize: const Size(44, 44)),
                      child: Text(action.label),
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}
