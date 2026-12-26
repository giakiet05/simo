import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';
import '../assistant/assistant_page.dart';
import '../manage/manage_page.dart';
import '../overview/overview_page.dart';
import '../stats/stats_page.dart';
import '../transactions/transactions_page.dart';
import 'tabs.dart';

/// The four tabs with the assistant in the middle.
class Shell extends ConsumerStatefulWidget {
  /// Creates the shell.
  const Shell({super.key});

  @override
  ConsumerState<Shell> createState() => _ShellState();
}

class _ShellState extends ConsumerState<Shell> {
  /// Tabs opened so far. They stay alive, the others are not loaded yet.
  final _opened = <AppTab>{};

  @override
  Widget build(BuildContext context) {
    ref
      ..watch(liveUpdatesProvider)
      // Forms need these even when the connection is lost right after the start.
      ..watch(walletsNowProvider)
      ..watch(categoriesNowProvider('expense'));
    final (:tab, stats: _) = ref.watch(tabProvider);
    _opened.add(tab);
    return PopScope(
      canPop: tab == AppTab.overview,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) ref.read(tabProvider.notifier).show(AppTab.overview);
      },
      child: Scaffold(
        body: IndexedStack(
          index: tab.index,
          children: [
            for (final item in AppTab.values)
              if (_opened.contains(item))
                switch (item) {
                  AppTab.overview => const OverviewPage(),
                  AppTab.transactions => const TransactionsPage(),
                  AppTab.manage => const ManagePage(),
                  AppTab.stats => const StatsPage(),
                }
              else
                const SizedBox.shrink(),
          ],
        ),
        bottomNavigationBar: _BottomBar(tab),
      ),
    );
  }
}

class _BottomBar extends ConsumerWidget {
  const _BottomBar(this.current);

  final AppTab current;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    Widget item(AppTab tab) {
      final active = tab == current;
      final color = active ? Palette.brand : Palette.muted;
      return Expanded(
        child: Semantics(
          button: true,
          selected: active,
          child: InkResponse(
            onTap: () => ref.read(tabProvider.notifier).show(tab),
            radius: 44,
            child: SizedBox(
              height: tabBarHeight,
              child: Column(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Line(tab.icon, size: 23, color: color, width: active ? 2.3 : 1.9),
                  const SizedBox(height: 4),
                  FittedBox(
                    child: Text(
                      l.t('nav.${tab.name}'),
                      style: TextStyle(fontSize: 12, color: color, fontWeight: active ? FontWeight.w600 : FontWeight.w500),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      );
    }

    return DecoratedBox(
      decoration: const BoxDecoration(
        color: Colors.white,
        border: Border(top: BorderSide(color: Palette.line)),
      ),
      child: SafeArea(
        top: false,
        minimum: const EdgeInsets.only(bottom: tabBarGap),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 6),
          child: Row(
            children: [
              item(AppTab.overview),
              item(AppTab.transactions),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 6),
                child: SizedBox.square(
                  dimension: 60,
                  child: IconButton.filled(
                    tooltip: l.t('nav.assistant'),
                    style: IconButton.styleFrom(backgroundColor: Palette.brand),
                    onPressed: () => openPage<void>(context, const AssistantPage()),
                    icon: const Line(LineIcon.sparkles, size: 27, color: Colors.white),
                  ),
                ),
              ),
              item(AppTab.manage),
              item(AppTab.stats),
            ],
          ),
        ),
      ),
    );
  }
}
