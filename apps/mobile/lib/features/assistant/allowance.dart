import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/l10n.dart';
import '../../ui/controls.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';

/// From this share on the ring turns yellow, like a monthly limit that is 75% used.
const _low = 25;

/// Light red that stays readable on the teal header.
const _usedUp = Color(0xFFFFB9B3);

/// What may still be asked today.
class Allowance {
  /// Creates an allowance.
  const Allowance({required this.left, required this.resetsAt});

  /// Percent left, 0 only when nothing is.
  final int left;

  /// When it is full again.
  final DateTime resetsAt;

  /// Reads the server's answer, or returns null when there is none.
  ///
  /// An answer kept on the phone from an earlier day counts as full again.
  static Allowance? of(Object? data, {DateTime? now}) {
    if (data is! Map<String, dynamic>) return null;
    final moment = now ?? DateTime.now();
    var resetsAt = DateTime.parse(data['resets_at'] as String);
    if (resetsAt.isAfter(moment)) return Allowance(left: data['left_percent'] as int, resetsAt: resetsAt);
    while (!resetsAt.isAfter(moment)) {
      resetsAt = resetsAt.add(const Duration(days: 1));
    }
    return Allowance(left: 100, resetsAt: resetsAt);
  }

  /// Whether nothing is left.
  bool get isUsedUp => left <= 0;

  /// Time until the reset.
  Duration get wait => resetsAt.difference(DateTime.now());

  /// The reset on the user's clock.
  String clock(L10n l) => l.time(resetsAt.toUtc().toIso8601String());

  /// The time until the reset in words, like "5 giờ 20 phút".
  String waitText(L10n l) {
    // Rounded up, so the last minute does not read as zero.
    final minutes = (wait.inSeconds / 60).ceil();
    final (hours, rest) = (minutes ~/ 60, minutes % 60);
    return [
      if (hours > 0) l.t('ai.allowanceHours', {'count': hours}),
      if (rest > 0 || hours == 0) l.t('ai.allowanceMinutes', {'count': rest}),
    ].join(' ');
  }
}

/// The ring on the header. It empties during the day and opens the details.
class AllowanceButton extends ConsumerWidget {
  /// Creates the ring.
  const AllowanceButton(this.allowance, {super.key});

  /// What it shows.
  final Allowance allowance;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return IconButton(
      tooltip: '${l.t('ai.allowance')}, ${l.t('ai.allowanceLeft', {'percent': allowance.left})}',
      constraints: const BoxConstraints.tightFor(width: 44, height: 44),
      onPressed: () => _open(context),
      icon: allowance.isUsedUp
          ? const Line(LineIcon.circleAlert, size: 24, width: 2.6, color: _usedUp)
          : SizedBox.square(
              dimension: 19,
              child: ExcludeSemantics(
                child: CircularProgressIndicator(
                  value: allowance.left / 100,
                  strokeWidth: 3,
                  strokeCap: StrokeCap.round,
                  color: allowance.left <= _low ? Palette.yellow : Colors.white,
                  backgroundColor: Colors.white.withValues(alpha: 0.3),
                ),
              ),
            ),
    );
  }

  /// Opens the bubble under the ring. As a route, so the back button closes it too.
  Future<void> _open(BuildContext context) {
    final ring = context.findRenderObject()! as RenderBox;
    final center = ring.localToGlobal(ring.size.center(Offset.zero));
    return showGeneralDialog<void>(
      context: context,
      barrierDismissible: true,
      barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
      barrierColor: Colors.transparent,
      transitionDuration: const Duration(milliseconds: 140),
      transitionBuilder: (_, animation, _, child) => FadeTransition(opacity: animation, child: child),
      pageBuilder: (_, _, _) => _Bubble(allowance, pointer: center),
    );
  }
}

class _Bubble extends ConsumerWidget {
  const _Bubble(this.allowance, {required this.pointer});

  final Allowance allowance;
  final Offset pointer;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final screen = MediaQuery.sizeOf(context).width;
    final (bar, ink) = switch (allowance.left) {
      <= 0 => (Palette.expense, Palette.lossInk),
      <= _low => (Palette.near, Palette.nearInk),
      _ => (Palette.brand, Palette.brand),
    };
    const margin = 16.0, tip = 14.0;
    return Stack(
      children: [
        Positioned(
          top: pointer.dy + 26,
          right: margin,
          width: (screen - 2 * margin).clamp(0, 300),
          child: Material(
            color: Colors.white,
            elevation: 12,
            shadowColor: const Color(0x660A2623),
            borderRadius: BorderRadius.circular(22),
            child: Padding(
              padding: const EdgeInsets.fromLTRB(18, 15, 18, 16),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      Expanded(child: Text(l.t('ai.allowance'), style: Styles.body)),
                      Text(l.t('ai.allowanceLeft', {'percent': allowance.left}), style: Styles.title.copyWith(fontSize: 17, color: ink)),
                    ],
                  ),
                  const SizedBox(height: 10),
                  ProgressBar(allowance.left / 100, color: bar, track: Palette.rail, height: 10),
                  const SizedBox(height: 9),
                  Wrap(
                    alignment: WrapAlignment.spaceBetween,
                    children: [
                      Text(l.t('ai.allowanceResets', {'time': allowance.clock(l)}), style: Styles.label),
                      Text(l.t('ai.allowanceIn', {'time': allowance.waitText(l)}), style: Styles.label),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ),
        Positioned(
          top: pointer.dy + 26 - tip / 2 + 1,
          left: pointer.dx - tip / 2,
          child: Transform.rotate(
            angle: 0.785398,
            child: const SizedBox.square(
              dimension: tip,
              child: DecoratedBox(
                decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.all(Radius.circular(3))),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

/// Takes the place of the text box once nothing is left.
class AllowanceUsedUp extends ConsumerWidget {
  /// Creates the bar.
  const AllowanceUsedUp(this.allowance, {super.key});

  /// Says when it is full again.
  final Allowance allowance;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 6, 16, 10),
      child: SafeArea(
        top: false,
        child: Container(
          constraints: const BoxConstraints(minHeight: 52),
          padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 10),
          decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(26)),
          child: Row(
            children: [
              Expanded(child: Text(l.t('ai.allowanceOut'), style: Styles.body)),
              const SizedBox(width: 12),
              Text(l.t('ai.allowanceBack', {'time': allowance.clock(l)}), style: Styles.label),
            ],
          ),
        ),
      ),
    );
  }
}
