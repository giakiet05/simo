import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';
import '../transactions/transaction_form.dart';

/// Sets the order of the categories by dragging, which every picker follows.
class SortCategoriesPage extends ConsumerStatefulWidget {
  /// Creates the screen, starting with one [kind].
  const SortCategoriesPage({this.kind = 'expense', super.key});

  /// 'expense' or 'income'.
  final String kind;

  @override
  ConsumerState<SortCategoriesPage> createState() => _SortCategoriesPageState();
}

class _SortCategoriesPageState extends ConsumerState<SortCategoriesPage> {
  late String _kind = widget.kind;

  /// The order after a drop, until the server has it.
  List<Category>? _moved;

  Future<void> _drop(List<Category> items, int from, int to) async {
    if (from == to) return;
    final next = [...items];
    next.insert(to, next.removeAt(from));
    setState(() => _moved = next);
    final body = {
      'kind': _kind,
      'ids': [for (final category in next) category.id],
    };
    await ref.read(changesProvider).run((api) => api.put('/categories/order', body));
    // The list follows the server again. After a failure that is the old order.
    if (!mounted || _moved != next) return;
    await ref.read(resourceProvider('/categories?month=${ref.read(l10nProvider).today.substring(0, 7)}').future).catchError((_) => null);
    if (mounted && _moved == next) setState(() => _moved = null);
  }

  Widget _row(Category category, int index) => Material(
    key: ValueKey(category.id),
    color: Colors.transparent,
    child: SizedBox(
      height: 60,
      child: Row(
        children: [
          const SizedBox(width: 16),
          Tile(category.icon, color: category.color),
          const SizedBox(width: 12),
          Expanded(
            child: Text(category.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
          ),
          Semantics(
            label: ref.read(l10nProvider).t('common.moveItem', {'name': category.name}),
            child: ReorderableDragStartListener(
              index: index,
              child: const SizedBox(
                width: 56,
                height: 60,
                child: ColoredBox(
                  color: Colors.transparent,
                  child: Center(child: Line(LineIcon.equal, size: 22, color: Palette.muted)),
                ),
              ),
            ),
          ),
        ],
      ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final List<Category> items = _moved ?? ref.watch(categoriesNowProvider(_kind));
    return SheetPage(
      title: l.t('category.sort'),
      children: [
        Segmented(
          options: kindOptions(l),
          value: _kind,
          onChanged: (kind) => setState(() {
            _kind = kind;
            _moved = null;
          }),
        ),
        const SizedBox(height: 14),
        CardBox(
          padding: const EdgeInsets.symmetric(vertical: 6),
          children: [
            ReorderableListView(
              shrinkWrap: true,
              physics: const NeverScrollableScrollPhysics(),
              buildDefaultDragHandles: false,
              proxyDecorator: (child, _, _) => Material(color: Colors.white, elevation: 6, borderRadius: BorderRadius.circular(20), child: child),
              onReorderItem: (from, to) => _drop(items, from, to),
              children: [for (final (index, category) in items.indexed) _row(category, index)],
            ),
          ],
        ),
      ],
    );
  }
}
