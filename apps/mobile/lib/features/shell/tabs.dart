import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/session.dart';
import '../../ui/line_icon.dart';

/// The tabs of the bottom bar. The assistant button sits between the second and third.
enum AppTab {
  overview(LineIcon.house),
  transactions(LineIcon.list),
  manage(LineIcon.layoutGrid),
  stats(LineIcon.chartNoAxesColumn);

  const AppTab(this.icon);

  /// Icon in the bar.
  final LineIcon icon;
}

/// The two halves of the statistics tab.
enum StatsView {
  /// Income, spending and what is left over time.
  flow,

  /// Totals by category.
  categories,
}

/// The open tab and the open half of the statistics.
class Tabs extends Notifier<({AppTab tab, StatsView stats})> {
  @override
  ({AppTab tab, StatsView stats}) build() {
    // Another user starts on the first tab.
    ref.watch(sessionProvider);
    return (tab: AppTab.overview, stats: StatsView.flow);
  }

  /// Opens a tab.
  void show(AppTab tab) => state = (tab: tab, stats: state.stats);

  /// Opens the statistics.
  void showStats(StatsView stats) => state = (tab: AppTab.stats, stats: stats);
}

/// Provides the open tab.
final tabProvider = NotifierProvider<Tabs, ({AppTab tab, StatsView stats})>(Tabs.new);
