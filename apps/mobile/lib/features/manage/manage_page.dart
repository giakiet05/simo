import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/theme.dart';
import '../categories/category_pages.dart';
import '../categories/sort_categories_page.dart';
import '../debts/debts_page.dart';
import '../goals/goals_page.dart';
import '../recurring/recurring_pages.dart';
import '../transactions/transaction_form.dart';
import '../transactions/transaction_rows.dart';
import '../wallets/wallet_form.dart';
import '../wallets/wallets_page.dart';
import 'quick_entries_page.dart';

/// Wallets, categories, quick entries, goals, recurring rules and debts in one place.
class ManagePage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ManagePage({super.key});

  @override
  ConsumerState<ManagePage> createState() => _ManagePageState();
}

class _ManagePageState extends ConsumerState<ManagePage> {
  String _kind = 'expense';

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final wallets = ref.wallets;
    final categories = ref.categories(monthOf(l.today));
    void open(Widget page) => openPage<void>(context, page);
    return SheetPage(
      title: l.t('nav.manage'),
      leave: Leave.none,
      header: HeaderFigure(l.t('wallet.total'), l.money(wallets.value?.totalAssets ?? 0)),
      children: [
        SectionTitle(l.t('nav.wallets'), icon: LineIcon.wallet, onTap: () => open(const WalletsPage())),
        Load(
          wallets,
          heights: const [206],
          builder: (data) => TileGrid(columns: 2, gap: 10, children: [for (final wallet in data.items) _WalletBox(wallet)]),
        ),
        const SizedBox(height: 10),
        MainButton(
          l.t('wallet.add'),
          icon: LineIcon.plus,
          kind: ButtonKind.soft,
          height: 48,
          onPressed: () => open(WalletForm(starter: wallets.value?.items.isEmpty ?? false)),
        ),
        const SizedBox(height: 14),
        SectionTitle(
          l.t('nav.categories'),
          icon: LineIcon.tag,
          trailing: TextButton.icon(
            onPressed: () => open(SortCategoriesPage(kind: _kind)),
            style: TextButton.styleFrom(minimumSize: const Size(44, 44), padding: const EdgeInsets.only(left: 12)),
            icon: const Line(LineIcon.arrowUpDown, size: 17, color: Palette.brand),
            label: Text(l.t('common.sort')),
          ),
        ),
        Segmented(options: kindOptions(l), value: _kind, onChanged: (kind) => setState(() => _kind = kind)),
        const SizedBox(height: 8),
        Load(
          categories,
          heights: const [170],
          builder: (categories) => TileGrid(
            children: [
              for (final category in categories.where((category) => category.kind == _kind))
                GridChoice(
                  leading: Tile(category.icon, color: category.color, size: 46),
                  label: category.name,
                  onTap: () => open(CategoryPage(category.id)),
                ),
              GridChoice(
                leading: Container(
                  width: 46,
                  height: 46,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(color: Palette.soft, borderRadius: BorderRadius.circular(16)),
                  child: const Line(LineIcon.plus, color: Palette.brand),
                ),
                label: l.t('common.add'),
                onTap: () => open(CategoryForm(kind: _kind)),
              ),
            ],
          ),
        ),
        const SizedBox(height: 14),
        SectionTitle(l.t('settings.quick'), icon: LineIcon.zap, onTap: () => open(const QuickEntriesPage())),
        Load(
          ref.quickEntries,
          heights: const [108],
          builder: (items) {
            final pinned = pinnedEntries(items);
            return pinned.isEmpty
                ? MainButton(
                    l.t('settings.quickAdd'),
                    icon: LineIcon.plus,
                    kind: ButtonKind.soft,
                    height: 48,
                    onPressed: () => open(const QuickEntryForm()),
                  )
                : CardBox(
                    padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 7),
                    children: [QuickGrid(pinned, onTap: (_) => open(const QuickEntriesPage()))],
                  );
          },
        ),
        const SizedBox(height: 14),
        SectionTitle(l.t('nav.goals'), icon: LineIcon.target, onTap: () => open(const GoalsPage())),
        Load(
          ref.goals,
          heights: const [120],
          builder: (goals) {
            final active = goals.where((goal) => goal.completedOn == null).take(3).toList();
            return active.isEmpty
                ? MainButton(l.t('goal.add'), icon: LineIcon.plus, kind: ButtonKind.soft, height: 48, onPressed: () => open(const GoalForm()))
                : CardBox(children: [for (final goal in active) GoalRow(goal)]);
          },
        ),
        const SizedBox(height: 14),
        SectionTitle(l.t('nav.recurring'), icon: LineIcon.refreshCw, onTap: () => open(const RecurringPage())),
        Load(
          ref.recurring,
          heights: const [66],
          builder: (data) {
            final next = ([...data.items.where((rule) => rule.isActive)]..sort((a, b) => a.nextRunOn.compareTo(b.nextRunOn))).firstOrNull;
            if (next == null) {
              return MainButton(
                l.t('recurring.add'),
                icon: LineIcon.plus,
                kind: ButtonKind.soft,
                height: 48,
                onPressed: () => open(const RecurringForm()),
              );
            }
            final days = daysBetween(l.today, next.nextRunOn);
            return CardBox(
              children: [
                ListRow(
                  leading: Tile(next.categoryIcon, color: next.categoryColor),
                  title: next.name,
                  detail: days > 1 ? l.t('recurring.inDays', {'days': days}) : l.relative(next.nextRunOn),
                  amount: l.flow(next.kind, next.amount),
                  amountColor: kindColor(next.kind),
                  onTap: () => open(const RecurringPage()),
                ),
              ],
            );
          },
        ),
        const SizedBox(height: 14),
        SectionTitle(l.t('nav.debts'), icon: LineIcon.user, onTap: () => open(const DebtsPage())),
        Load(
          ref.debts,
          heights: const [70],
          builder: (data) => ButtonRow(
            children: [
              for (final (key, amount, sign) in [('debt.owesMe', data.owedToMe, 1), ('debt.iOwe', data.owedByMe, -1)])
                Material(
                  color: Palette.card,
                  borderRadius: BorderRadius.circular(22),
                  clipBehavior: Clip.antiAlias,
                  child: InkWell(
                    onTap: () => open(const DebtsPage()),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(l.t(key), style: Styles.label),
                          FittedBox(
                            fit: BoxFit.scaleDown,
                            child: Text(l.short(amount), style: Styles.heading.copyWith(color: signColor(sign * double.parse(amount)))),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _WalletBox extends ConsumerWidget {
  const _WalletBox(this.wallet);

  final Wallet wallet;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Material(
      color: Palette.card,
      borderRadius: BorderRadius.circular(22),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => openPage<void>(context, WalletPage(wallet.id)),
        child: Stack(
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(14, 14, 12, 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Tile(wallet.icon, color: wallet.color, size: 30),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          wallet.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Styles.section.copyWith(fontWeight: FontWeight.w500),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 7),
                  FittedBox(
                    fit: BoxFit.scaleDown,
                    child: Text(l.short(wallet.balance), style: Styles.strong),
                  ),
                ],
              ),
            ),
            // In the corner, so it takes no room from the name.
            if (wallet.isDefault) Positioned(top: 0, right: 0, child: Pill.corner(l.t('common.default'))),
          ],
        ),
      ),
    );
  }
}
