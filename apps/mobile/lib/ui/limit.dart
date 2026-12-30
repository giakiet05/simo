import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/data.dart';
import '../core/limit.dart';
import 'controls.dart';
import 'theme.dart';

/// How much of a monthly limit is used: a bar over the words. Every screen shows a limit this way.
class LimitUse extends ConsumerWidget {
  /// Creates the bar. [onHeader] is the larger look on the teal header.
  const LimitUse({required this.total, required this.limit, this.onHeader = false, this.hidden = false, super.key});

  /// Money spent this month.
  final double total;

  /// The most that should be spent.
  final double limit;

  /// White words, so only the bar tells how close the limit is.
  final bool onHeader;

  /// Masks money amounts while keeping the bar and percentage visible.
  final bool hidden;

  static const _hiddenAmount = '••••••';

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final (:percent, :over, :state) = limitUse(total, limit);
    final (bar, ink) = switch (state) {
      LimitState.ok => (onHeader ? Palette.mint : Palette.limit, Palette.muted),
      LimitState.near => (onHeader ? Palette.yellow : Palette.near, Palette.nearInk),
      LimitState.over => (onHeader ? Palette.overOnBrand : Palette.expense, Palette.lossInk),
    };
    final style = onHeader ? const TextStyle(fontSize: 13.5) : Styles.small.copyWith(color: ink);
    final amount = hidden ? _hiddenAmount : l.compact(limit);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ProgressBar(percent / 100, color: bar, track: onHeader ? Palette.deep : Palette.rail, height: onHeader ? 8 : 4),
        SizedBox(height: onHeader ? 6 : 2),
        Row(
          children: [
            Expanded(
              child: Text(
                over > 0 ? l.t('limit.over', {'amount': amount, 'over': hidden ? _hiddenAmount : l.money(over)}) : l.t('limit.text', {'amount': amount}),
                style: style,
              ),
            ),
            const SizedBox(width: 8),
            Text('${percent.round()}%', style: style.copyWith(fontWeight: FontWeight.w500)),
          ],
        ),
      ],
    );
  }
}
