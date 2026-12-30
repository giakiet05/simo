import 'package:flutter/material.dart' hide FormState;
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/config.dart';
import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/ids.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../core/session.dart';
import '../../core/update.dart';
import '../../ui/charts.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/theme.dart';
import '../assistant/assistant_page.dart';
import '../categories/category_pages.dart';
import '../manage/quick_entries_page.dart';
import '../notices/notices_page.dart';
import '../settings/settings_page.dart';
import '../shell/tabs.dart';
import '../transactions/transaction_form.dart';
import '../transactions/transaction_rows.dart';
import '../wallets/wallet_form.dart';
import '../wallets/wallets_page.dart';

/// Whether amounts on the first screen are masked. Remembered on this phone.
class HideAmounts extends Notifier<bool> {
  static const _key = 'hide_amounts';

  @override
  bool build() => ref.watch(prefsProvider).getBool(_key) ?? false;

  /// Shows or masks the amounts.
  void toggle() {
    state = !state;
    ref.read(prefsProvider).setBool(_key, state);
  }
}

/// Provides whether amounts are masked.
final hideAmountsProvider = NotifierProvider<HideAmounts, bool>(HideAmounts.new);

/// The first screen: total assets, quick entries, charts and the latest activity.
class OverviewPage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const OverviewPage({super.key});

  @override
  ConsumerState<OverviewPage> createState() => _OverviewPageState();
}

class _OverviewPageState extends ConsumerState<OverviewPage> {
  /// Null means the current month, which moves on by itself.
  String? _month;

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final hidden = ref.watch(hideAmountsProvider);
    final month = _month ?? monthOf(l.today);
    final overview = ref.overview(month);
    final hasUnread = (ref.notices.value?.unread ?? 0) > 0;
    final profile = ref.profile.value;
    final steps = profile?.onboarding;
    final starting = steps != null && !(steps.hasWallet && steps.hasTransaction);
    void pick(String month) => setState(() => _month = month == monthOf(l.today) ? null : month);
    return SheetPage(
      titleBar: SizedBox(
        height: 56,
        child: Row(
          children: [
            const Logo(),
            const SizedBox(width: 8),
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: FittedBox(
                  fit: BoxFit.scaleDown,
                  alignment: Alignment.centerLeft,
                  child: MonthButton(value: month, onChanged: pick),
                ),
              ),
            ),
            IconAction(
              hidden ? LineIcon.eyeOff : LineIcon.eye,
              label: l.t(hidden ? 'home.show' : 'home.hide'),
              onPressed: ref.read(hideAmountsProvider.notifier).toggle,
            ),
            _BellAction(
              hasUnread: hasUnread,
              label: l.t(hasUnread ? 'notices.unread' : 'notices.title'),
              onPressed: () => openPage<void>(context, const NoticesPage()),
            ),
            Semantics(
              button: true,
              label: l.t('nav.settings'),
              excludeSemantics: true,
              child: InkResponse(
                radius: 26,
                onTap: () => openPage<void>(context, const SettingsPage()),
                child: Padding(padding: const EdgeInsets.all(5), child: Avatar(profile)),
              ),
            ),
          ],
        ),
      ),
      header: _Assets(overview.value, hidden: hidden),
      leave: Leave.none,
      floating: const AddButton(),
      children: [
        if (Config.selfUpdate) const _UpdateBanner(),
        Load(
          overview,
          heights: const [96, 340, 190],
          builder: (data) => starting ? _FirstSteps(steps) : _Content(data, hidden: hidden, month: month),
        ),
      ],
    );
  }
}

/// Compact banner shown on the overview when a newer direct-flavor APK is available.
class _UpdateBanner extends ConsumerWidget {
  const _UpdateBanner();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final update = ref.watch(updateProvider);
    if (update.dismissed || update.info == null) return const SizedBox.shrink();
    final show = update.phase == UpdatePhase.available ||
        update.phase == UpdatePhase.downloading ||
        update.phase == UpdatePhase.permissionNeeded ||
        update.phase == UpdatePhase.error;
    if (!show) return const SizedBox.shrink();

    final controller = ref.read(updateProvider.notifier);
    final percent = (update.progress * 100).round();
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Material(
        color: Palette.soft,
        borderRadius: BorderRadius.circular(20),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 10, 10, 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Row(
                children: [
                  const Line(LineIcon.download, size: 20, color: Palette.brand),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          update.phase == UpdatePhase.downloading
                              ? l.t('update.downloading', {'percent': percent})
                              : l.t('update.available', {'version': update.info!.version}),
                          style: Styles.strong,
                        ),
                        if (update.phase == UpdatePhase.permissionNeeded)
                          Text(l.t('update.permission'), style: Styles.small)
                        else if (update.phase == UpdatePhase.error)
                          Text(l.t('update.failed'), style: Styles.small.copyWith(color: Palette.expense)),
                      ],
                    ),
                  ),
                  if (update.phase != UpdatePhase.downloading) ...[
                    TextButton(
                      onPressed: controller.install,
                      style: TextButton.styleFrom(
                        backgroundColor: Palette.brand,
                        foregroundColor: Colors.white,
                        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
                        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
                      ),
                      child: Text(l.t('update.button'), style: const TextStyle(fontWeight: FontWeight.w600)),
                    ),
                    IconButton(
                      icon: const Line(LineIcon.x, size: 16, color: Palette.muted),
                      tooltip: l.t('common.close'),
                      onPressed: controller.dismiss,
                    ),
                  ],
                ],
              ),
              if (update.phase == UpdatePhase.downloading) ...[
                const SizedBox(height: 8),
                ClipRRect(
                  borderRadius: BorderRadius.circular(4),
                  child: LinearProgressIndicator(
                    value: update.progress > 0 ? update.progress : null,
                    color: Palette.brand,
                    backgroundColor: Colors.white,
                  ),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// Bell button in the overview bar with a yellow unread dot when notices are unread.
class _BellAction extends StatelessWidget {
  const _BellAction({required this.hasUnread, required this.label, required this.onPressed});

  final bool hasUnread;
  final String label;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      child: InkResponse(
        radius: 24,
        onTap: onPressed,
        child: SizedBox(
          width: 44,
          height: 48,
          child: Center(
            child: Stack(
              clipBehavior: Clip.none,
              children: [
                const Line(LineIcon.bell, size: 23, color: Colors.white),
                if (hasUnread)
                  Positioned(
                    top: -1,
                    right: 0,
                    child: Container(
                      width: 9,
                      height: 9,
                      decoration: BoxDecoration(
                        color: const Color(0xFFFFC94D),
                        shape: BoxShape.circle,
                        border: Border.all(color: Palette.brand, width: 1.5),
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// The user's Google photo in a circle, or the first letter of their name without one.
class Avatar extends StatelessWidget {
  /// Creates the circle.
  const Avatar(this.profile, {this.size = 34, super.key});

  /// The user, or null while loading.
  final Profile? profile;

  /// Diameter.
  final double size;

  @override
  Widget build(BuildContext context) {
    final name = profile?.displayName ?? '';
    final url = profile?.avatarUrl ?? '';
    final letter = Text(
      name.isEmpty ? '' : name.characters.first.toUpperCase(),
      style: TextStyle(fontSize: size * 0.42, fontWeight: FontWeight.w600, color: Palette.brand),
    );
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      clipBehavior: Clip.antiAlias,
      decoration: const BoxDecoration(shape: BoxShape.circle, color: Colors.white),
      child: url.isEmpty
          ? letter
          : Image.network(
              url,
              width: size,
              height: size,
              fit: BoxFit.cover,
              errorBuilder: (_, _, _) => Center(child: letter),
            ),
    );
  }
}

/// Everything the user owns now. Tapping opens the wallets.
class _Assets extends ConsumerWidget {
  const _Assets(this.data, {required this.hidden});

  final Overview? data;
  final bool hidden;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final label = l.t('wallet.total');
    void open() => openPage<void>(context, const WalletsPage());
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: switch (data) {
        // The size of the number is kept, so nothing jumps when it arrives.
        null => Opacity(opacity: 0.4, child: HeaderFigure(label, '–', opens: true, onTap: open)),
        final data => HeaderFigure(label, hidden ? hiddenAmount : l.money(data.totalAssets), opens: true, onTap: open),
      },
    );
  }
}

class _Content extends ConsumerWidget {
  const _Content(this.data, {required this.hidden, required this.month});

  final Overview data;
  final bool hidden;
  final String month;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final tabs = ref.read(tabProvider.notifier);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _QuickEntries(data.quickEntries, hidden: hidden),
        const SizedBox(height: 10),
        SectionTitle(l.t('home.byCategory'), onTap: () => tabs.showStats(StatsView.categories)),
        CardBox(
          children: [
            if (data.categories.isEmpty)
              Empty(l.t('home.noSpending'))
            else
              CategoryBars([
                for (final item in data.categories) barOf(item),
              ], hidden: hidden, onPick: (id) => openPage<void>(context, CategoryPage(id, month: month))),
          ],
        ),
        const SizedBox(height: 10),
        SectionTitle(l.t('home.byMonth'), onTap: () => tabs.showStats(StatsView.flow)),
        CardBox(
          padding: const EdgeInsets.fromLTRB(10, 14, 10, 10),
          children: [MonthBars(items: data.expenseByMonth, selected: month, hidden: hidden)],
        ),
        if (data.recentTransactions.isNotEmpty) ...[
          const SizedBox(height: 10),
          SectionTitle(l.t('home.recent'), onTap: () => tabs.show(AppTab.transactions)),
          for (final item in data.recentTransactions.take(5)) TransactionRow(item, dated: true, hidden: hidden),
        ],
      ],
    );
  }
}

/// Up to five entries that are recorded with one tap. The title opens the screen that changes them.
class _QuickEntries extends ConsumerStatefulWidget {
  const _QuickEntries(this.entries, {required this.hidden});

  final List<QuickEntry> entries;
  final bool hidden;

  @override
  ConsumerState<_QuickEntries> createState() => _QuickEntriesState();
}

class _QuickEntriesState extends ConsumerState<_QuickEntries> {
  bool _busy = false;

  Future<void> _record(QuickEntry entry, L10n l) async {
    // A second tap while saving would record the expense twice.
    if (_busy) return;
    setState(() => _busy = true);
    HapticFeedback.lightImpact();
    await ref
        .read(changesProvider)
        .run(
          (api) => api.post('/quick-entries/${entry.id}/record', {'transaction_id': newId()}),
          done: (_) => l.t('tx.savedIn', {'amount': l.money(entry.amount), 'category': entry.name}),
        );
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionTitle(l.t('home.quick'), onTap: () => openPage<void>(context, const QuickEntriesPage())),
        if (widget.entries.isEmpty)
          MainButton(
            l.t('settings.quickAdd'),
            icon: LineIcon.plus,
            kind: ButtonKind.soft,
            height: 48,
            onPressed: () => openPage<void>(context, const QuickEntryForm()),
          )
        else
          QuickGrid(widget.entries, hidden: widget.hidden, onTap: _busy ? null : (entry) => _record(entry, l)),
      ],
    );
  }
}

/// Two steps that make the app useful for a new account.
class _FirstSteps extends ConsumerWidget {
  const _FirstSteps(this.steps);

  final Onboarding steps;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final items = [
      ('home.stepWallet', steps.hasWallet, () => openPage<void>(context, const WalletForm(starter: true))),
      ('home.stepFirst', false, steps.hasWallet ? () => openPage<void>(context, const AddTransactionPage()) : null),
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionTitle(l.t('home.start')),
        CardBox(
          children: [
            for (final (index, (key, done, open)) in items.indexed)
              InkWell(
                onTap: done ? null : open,
                child: SizedBox(
                  height: 62,
                  child: Row(
                    children: [
                      Container(
                        width: 40,
                        height: 40,
                        alignment: Alignment.center,
                        decoration: BoxDecoration(shape: BoxShape.circle, color: done ? Palette.brand : Palette.soft),
                        child: done
                            ? const Line(LineIcon.check, size: 20, color: Colors.white, width: 2.6)
                            : Text('${index + 1}', style: Styles.strong.copyWith(color: Palette.brand)),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(l.t(key), style: Styles.body.copyWith(color: done || open == null ? Palette.muted : null)),
                      ),
                      if (!done && open != null) const Line(LineIcon.chevronRight, size: 19, color: Palette.muted),
                    ],
                  ),
                ),
              ),
          ],
        ),
        const SizedBox(height: 16),
        Material(
          color: Palette.soft,
          borderRadius: BorderRadius.circular(24),
          clipBehavior: Clip.antiAlias,
          child: InkWell(
            onTap: () => openPage<void>(context, const AssistantPage()),
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Row(
                children: [
                  Container(
                    width: 44,
                    height: 44,
                    alignment: Alignment.center,
                    decoration: const BoxDecoration(shape: BoxShape.circle, color: Palette.brand),
                    child: const Line(LineIcon.sparkles, color: Colors.white, size: 21),
                  ),
                  const SizedBox(width: 12),
                  Expanded(child: Text(l.t('home.orAssistant'), style: Styles.body)),
                  const Line(LineIcon.chevronRight, size: 19, color: Palette.muted),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }
}
