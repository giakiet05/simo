import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';
import '../../ui/toast.dart';
import '../categories/category_pages.dart';
import '../recurring/regular_page.dart';
import '../transactions/filter.dart';
import '../transactions/transaction_form.dart';
import '../transactions/transactions_page.dart';
import 'notice_text.dart';

const _noticeGroups = [
  (key: 'limit', label: 'notices.kindLimit'),
  (key: 'short', label: 'notices.kindShort'),
  (key: 'regular', label: 'notices.kindRegular'),
  (key: 'week', label: 'notices.kindWeek'),
];

/// Lists proactive notices grouped by Today and Earlier. Opening the screen marks all
/// visible notices as read while keeping unread dots until the user leaves.
class NoticesPage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const NoticesPage({super.key});

  @override
  ConsumerState<NoticesPage> createState() => _NoticesPageState();
}

class _NoticesPageState extends ConsumerState<NoticesPage> {
  Set<String>? _unreadSnapshot;
  bool _markedRead = false;

  void _captureAndMarkRead(NoticeList data) {
    _unreadSnapshot ??= {
      for (final item in data.items)
        if (!item.read) item.id,
    };
    if (_markedRead || data.unread == 0 || data.items.isEmpty) return;
    _markedRead = true;
    final newestId = data.items.first.id;
    unawaited(
      ref
          .read(apiProvider)
          .post('/notices/read', {'through': newestId})
          .then((_) {
            if (mounted) ref.read(revisionProvider.notifier).bump();
          })
          .catchError((_) {
            // Best-effort mark-read; offline state is shown by the banner.
          }),
    );
  }

  void _openNotice(BuildContext context, L10n l, NoticeView view) {
    switch (view) {
      case StandardNoticeView(kind: 'limit_soon' || 'limit_over', :final categoryId):
        final exists = categoryId != null && ref.read(categoriesNowProvider('expense')).any((cat) => cat.id == categoryId);
        if (!exists) {
          ref.read(toastProvider.notifier).show(Toast(l.t('err.NOT_FOUND'), isError: true));
          return;
        }
        openPage<void>(context, CategoryPage(categoryId));
      case StandardNoticeView(kind: 'short', :final walletId, :final missing):
        final exists = walletId != null && ref.read(walletsNowProvider).any((w) => w.id == walletId);
        if (!exists) {
          ref.read(toastProvider.notifier).show(Toast(l.t('err.NOT_FOUND'), isError: true));
          return;
        }
        openPage<void>(context, AddTransactionPage(transfer: true, to: walletId, initialAmount: missing));
      case StandardNoticeView(kind: 'price' || 'regular'):
        openPage<void>(context, const RegularPage());
      case StandardNoticeView():
        break;
      case WeekNoticeView(:final from, :final to):
        openPage<void>(
          context,
          TransactionsPage(
            initial: TransactionFilter(from: from, to: to),
          ),
        );
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final notices = ref.notices;
    // Keep wallet and category caches warm so deleted-item checks work immediately on tap.
    ref.watch(walletsNowProvider);
    ref.watch(categoriesNowProvider('expense'));

    if (notices.value case final data?) {
      _captureAndMarkRead(data);
    }

    return SheetPage(
      title: l.t('notices.title'),
      actions: [IconAction(LineIcon.settings, label: l.t('notices.settings'), onPressed: () => openPage<void>(context, const NoticeSettingsPage()))],
      children: [
        Load(
          notices,
          heights: const [140, 220],
          builder: (data) {
            final views = [for (final item in data.items) ?describeNotice(item, l)];
            if (views.isEmpty) return _EmptyNotices(l.t('notices.none'));
            final todayViews = [
              for (final view in views)
                if (view.createdDay == l.today) view,
            ];
            final earlierViews = [
              for (final view in views)
                if (view.createdDay != l.today) view,
            ];
            final unreadIds = _unreadSnapshot ?? const <String>{};
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (todayViews.isNotEmpty) ...[
                  _NoticeSection(
                    title: l.t('notices.today'),
                    items: todayViews,
                    unreadIds: unreadIds,
                    showDate: false,
                    l: l,
                    onTap: (view) => _openNotice(context, l, view),
                  ),
                  if (earlierViews.isNotEmpty) const SizedBox(height: 18),
                ],
                if (earlierViews.isNotEmpty)
                  _NoticeSection(
                    title: l.t('notices.earlier'),
                    items: earlierViews,
                    unreadIds: unreadIds,
                    showDate: true,
                    l: l,
                    onTap: (view) => _openNotice(context, l, view),
                  ),
              ],
            );
          },
        ),
      ],
    );
  }
}

class _EmptyNotices extends StatelessWidget {
  const _EmptyNotices(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(24, 96, 24, 48),
      child: Column(
        children: [
          Container(
            width: 76,
            height: 76,
            decoration: BoxDecoration(color: Palette.soft, borderRadius: BorderRadius.circular(26)),
            alignment: Alignment.center,
            child: const Line(LineIcon.bell, size: 34, color: Palette.brand),
          ),
          const SizedBox(height: 14),
          Text(text, textAlign: TextAlign.center, style: Styles.heading),
        ],
      ),
    );
  }
}

class _NoticeSection extends StatelessWidget {
  const _NoticeSection({
    required this.title,
    required this.items,
    required this.unreadIds,
    required this.showDate,
    required this.l,
    required this.onTap,
  });

  final String title;
  final List<NoticeView> items;
  final Set<String> unreadIds;
  final bool showDate;
  final L10n l;
  final void Function(NoticeView view) onTap;

  @override
  Widget build(BuildContext context) {
    final rows = [
      for (final item in items)
        if (item is StandardNoticeView) item,
    ];
    final weeks = [
      for (final item in items)
        if (item is WeekNoticeView) item,
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Text(title, style: Styles.heading),
        ),
        if (rows.isNotEmpty)
          CardBox(
            children: [
              for (final row in rows)
                _NoticeRowTile(view: row, unread: unreadIds.contains(row.id), showDate: showDate, l: l, onTap: () => onTap(row)),
            ],
          ),
        for (final week in weeks) ...[
          if (rows.isNotEmpty || week != weeks.first) const SizedBox(height: 10),
          _WeekSummaryCard(view: week, unread: unreadIds.contains(week.id), showDate: showDate, l: l, onTap: () => onTap(week)),
        ],
      ],
    );
  }
}

class _NoticeRowTile extends StatelessWidget {
  const _NoticeRowTile({required this.view, required this.unread, required this.showDate, required this.l, required this.onTap});

  final StandardNoticeView view;
  final bool unread;
  final bool showDate;
  final L10n l;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: 68),
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 10),
          child: Row(
            children: [
              Tile(view.icon, color: view.color, size: 40),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      view.title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Styles.body.copyWith(fontWeight: FontWeight.w600),
                    ),
                    const SizedBox(height: 2),
                    Text(view.detail, style: Styles.small.copyWith(fontSize: 13, height: 1.4)),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              if (unread)
                Semantics(
                  label: l.t('notices.unreadItem'),
                  child: Container(
                    width: 9,
                    height: 9,
                    decoration: const BoxDecoration(color: Palette.brand, shape: BoxShape.circle),
                  ),
                )
              else if (showDate)
                Text(l.date(view.createdDay), style: Styles.small),
            ],
          ),
        ),
      ),
    );
  }
}

class _WeekSummaryCard extends StatelessWidget {
  const _WeekSummaryCard({required this.view, required this.unread, required this.showDate, required this.l, required this.onTap});

  final WeekNoticeView view;
  final bool unread;
  final bool showDate;
  final L10n l;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.white,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(24),
        side: const BorderSide(color: Palette.line),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(view.title, style: Styles.body.copyWith(fontWeight: FontWeight.w600)),
                  ),
                  if (unread)
                    Semantics(
                      label: l.t('notices.unreadItem'),
                      child: Container(
                        width: 9,
                        height: 9,
                        decoration: const BoxDecoration(color: Palette.brand, shape: BoxShape.circle),
                      ),
                    )
                  else if (showDate)
                    Text(l.date(view.createdDay), style: Styles.small),
                ],
              ),
              const SizedBox(height: 6),
              Text(view.spent, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w600)),
              if (view.comparison case final comparison?) ...[
                const SizedBox(height: 2),
                Text(
                  comparison,
                  style: TextStyle(fontSize: 13, fontWeight: FontWeight.w500, color: view.comparisonLess ? Palette.income : Palette.muted),
                ),
              ],
              if (view.top.isNotEmpty) const SizedBox(height: 8),
              for (final cat in view.top)
                ConstrainedBox(
                  constraints: const BoxConstraints(minHeight: 38),
                  child: Row(
                    children: [
                      Tile(cat.icon, color: cat.color, size: 28),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Text(
                          cat.name ?? l.t('common.uncategorized'),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: const TextStyle(fontSize: 13.5),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Text(l.money(cat.total), style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w500)),
                    ],
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Switches for each proactive notice group. All four are enabled by default.
class NoticeSettingsPage extends ConsumerWidget {
  /// Creates the screen.
  const NoticeSettingsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final profile = ref.profile;
    final changes = ref.read(changesProvider);

    return SheetPage(
      title: l.t('notices.title'),
      children: [
        Load(
          profile,
          heights: const [240],
          builder: (user) {
            final muted = user.mutedNotices;
            Future<void> toggle(String group, bool enabled) async {
              final next = enabled
                  ? [
                      for (final item in muted)
                        if (item != group) item,
                    ]
                  : [...muted, group];
              await changes.run((api) => api.patch('/me', {'muted_notices': next}));
            }

            return CardBox(
              children: [
                for (final group in _noticeGroups)
                  SwitchRow(l.t(group.label), value: !muted.contains(group.key), onChanged: (enabled) => unawaited(toggle(group.key, enabled))),
              ],
            );
          },
        ),
      ],
    );
  }
}
