import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../ui/layout.dart';
import '../categories/category_pages.dart';
import '../debts/debts_page.dart';
import '../goals/goals_page.dart';
import '../manage/quick_entries_page.dart';
import '../recurring/recurring_pages.dart';
import '../settings/export_page.dart';
import '../settings/memories_page.dart';
import '../settings/settings_page.dart';
import '../shell/tabs.dart';
import '../transactions/filter.dart';
import '../transactions/transactions_page.dart';
import '../wallets/wallets_page.dart';

/// Names of the screens the assistant can open, as keys of the dictionaries.
const screenNames = {
  'overview': 'nav.overview',
  'transactions': 'nav.transactions',
  'stats': 'nav.stats',
  'wallets': 'nav.wallets',
  'categories': 'nav.categories',
  'debts': 'nav.debts',
  'goals': 'nav.goals',
  'recurring': 'nav.recurring',
  'quick_entries': 'settings.quick',
  'settings': 'nav.settings',
  'export': 'settings.export',
  'memories': 'memory.title',
};

/// Opens a screen by the name the assistant uses. Tabs close the conversation, other screens cover it.
void openScreen(BuildContext context, WidgetRef ref, String screen, {String? id, String? month}) {
  void tab(AppTab tab) {
    ref.read(tabProvider.notifier).show(tab);
    Navigator.of(context).popUntil((route) => route.isFirst);
  }

  final Widget? page = switch (screen) {
    'transactions' when month != null => TransactionsPage(initial: TransactionFilter(month: month)),
    'wallets' => id == null ? const WalletsPage() : WalletPage(id),
    'categories' when id != null => CategoryPage(id, month: month),
    'debts' => id == null ? const DebtsPage() : DebtPersonPage(id),
    'goals' => id == null ? const GoalsPage() : GoalPage(id),
    'recurring' => const RecurringPage(),
    'quick_entries' => const QuickEntriesPage(),
    'settings' => const SettingsPage(),
    'export' => const ExportPage(),
    'memories' => const MemoriesPage(),
    _ => null,
  };
  if (page != null) {
    openPage<void>(context, page);
    return;
  }
  tab(switch (screen) {
    'transactions' => AppTab.transactions,
    'categories' => AppTab.manage,
    'stats' => AppTab.stats,
    _ => AppTab.overview,
  });
}
