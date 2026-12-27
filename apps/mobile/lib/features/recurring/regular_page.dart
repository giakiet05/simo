import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/theme.dart';
import 'recurring_pages.dart';

/// Shows detected regular expenses and active recurring expenses with their yearly cost.
class RegularPage extends ConsumerWidget {
  /// Creates the screen.
  const RegularPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final regular = ref.regularPayments;
    final data = regular.value;
    return SheetPage(
      title: l.t('regular.title'),
      header: HeaderFigure(l.t('regular.yearly'), l.money(data?.yearly ?? '0')),
      children: [
        Load(
          regular,
          heights: const [136, 220],
          builder: (data) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (data.found.isNotEmpty) ...[
                Text(l.t('regular.found'), style: Styles.heading),
                const SizedBox(height: 8),
                for (final item in data.found) Padding(padding: const EdgeInsets.only(bottom: 10), child: _FoundCard(item)),
                if (data.tracked.isNotEmpty) const SizedBox(height: 8),
              ],
              if (data.tracked.isNotEmpty) ...[
                Text(l.t('regular.tracked'), style: Styles.heading),
                const SizedBox(height: 8),
                CardBox(
                  padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 2),
                  children: [
                    for (var i = 0; i < data.tracked.length; i++) ...[
                      if (i > 0) const Divider(height: 1, color: Palette.line),
                      _TrackedRow(data.tracked[i]),
                    ],
                  ],
                ),
              ],
            ],
          ),
        ),
      ],
    );
  }
}

class _FoundCard extends ConsumerWidget {
  const _FoundCard(this.item);

  final RegularPayment item;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final yearlyText = l.money(item.yearly);
    return Container(
      decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(24)),
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      child: Column(
        children: [
          Row(
            children: [
              Tile(item.categoryIcon, color: item.categoryColor, size: 40),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Styles.body.copyWith(fontWeight: FontWeight.w500),
                    ),
                    Text(
                      l.t(item.frequency == 'week' ? 'regular.weekly' : 'regular.monthly', {'amount': l.money(item.amount)}),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Styles.small,
                    ),
                    if (item.previousAmount != null)
                      Text(
                        l.t('regular.before', {'amount': l.money(item.previousAmount!)}),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: Styles.small.copyWith(color: const Color(0xFF6E4D00), fontWeight: FontWeight.w500),
                      ),
                  ],
                ),
              ),
              const SizedBox(width: 10),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(yearlyText, style: Styles.amount(yearlyText, Styles.body).copyWith(fontWeight: FontWeight.w600)),
                  Text(l.t('regular.perYear'), style: Styles.small),
                ],
              ),
            ],
          ),
          const SizedBox(height: 12),
          Row(
            children: [
              Expanded(
                child: _CardAction(
                  label: l.t('regular.ignore'),
                  background: Colors.white,
                  foreground: Palette.muted,
                  onTap: () => ref
                      .read(changesProvider)
                      .run(
                        (api) => api.post('/regular-payments/ignore', {'key': item.key}),
                        done: (_) => l.t('regular.ignored', {'name': item.name}),
                      ),
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: _CardAction(
                  label: l.t('regular.add'),
                  background: Palette.soft,
                  foreground: Palette.brand,
                  onTap: () => openPage<void>(context, RecurringForm(draft: item)),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _CardAction extends StatelessWidget {
  const _CardAction({required this.label, required this.background, required this.foreground, required this.onTap});

  final String label;
  final Color background;
  final Color foreground;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Material(
    color: background,
    borderRadius: BorderRadius.circular(16),
    clipBehavior: Clip.antiAlias,
    child: InkWell(
      onTap: onTap,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 44),
        child: Center(
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 8),
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: Styles.body.copyWith(fontWeight: FontWeight.w600, color: foreground),
            ),
          ),
        ),
      ),
    ),
  );
}

class _TrackedRow extends ConsumerWidget {
  const _TrackedRow(this.tracked);

  final TrackedRule tracked;

  String _subtitle(L10n l, RecurringRule rule) {
    final amount = l.money(rule.amount);
    if (rule.frequency == 'month' && rule.every == 1) return l.t('regular.monthly', {'amount': amount});
    if (rule.frequency == 'week' && rule.every == 1 && (rule.weekdays == null || rule.weekdays!.length == 1)) {
      return l.t('regular.weekly', {'amount': amount});
    }
    return '$amount ${scheduleOf(rule).describe(l).toLowerCase()}';
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final rule = tracked.rule;
    final yearlyText = l.money(tracked.yearly);
    return InkWell(
      onTap: () => openPage<void>(context, RecurringForm(rule: rule)),
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 64),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 10),
          child: Row(
            children: [
              Tile(rule.categoryIcon, color: rule.categoryColor, size: 40),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      rule.name,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Styles.body.copyWith(fontWeight: FontWeight.w500),
                    ),
                    Text(_subtitle(l, rule), maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.small),
                  ],
                ),
              ),
              const SizedBox(width: 10),
              Column(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(yearlyText, style: Styles.amount(yearlyText, Styles.body).copyWith(fontWeight: FontWeight.w600)),
                  Text(l.t('regular.perYear'), style: Styles.small),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
