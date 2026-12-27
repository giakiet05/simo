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
import '../transactions/filter.dart';
import '../transactions/transactions_page.dart';
import 'receipt.dart';
import 'receipt_page.dart';

/// Renders a scanned receipt proposal card inside the assistant conversation.
class ReceiptCard extends ConsumerStatefulWidget {
  /// Creates the receipt card.
  const ReceiptCard(this.card, {super.key});

  /// The chat card holding the receipt payload and action state.
  final ChatCard card;

  @override
  ConsumerState<ReceiptCard> createState() => _ReceiptCardState();
}

class _ReceiptCardState extends ConsumerState<ReceiptCard> {
  String? _status;
  String? _undoId;
  bool _undone = false;

  Future<void> _saveDirect() async {
    final actionId = widget.card.actionId;
    if (actionId == null) return;
    final l = ref.read(l10nProvider);
    final reply = await ref
        .read(changesProvider)
        .run((api) => api.post('/ai/actions/$actionId/confirm', const <String, Object?>{}), done: (_) => l.t('ai.saved'));
    if (reply == null || !mounted) return;
    final data = reply.data as Json;
    setState(() {
      _status = data['status'] as String?;
      _undoId = data['undo_id'] as String?;
    });
  }

  Future<void> _skip() async {
    final actionId = widget.card.actionId;
    if (actionId == null) return;
    final reply = await ref.read(changesProvider).run((api) => api.post('/ai/actions/$actionId/cancel'));
    if (reply == null || !mounted) return;
    setState(() => _status = (reply.data as Json)['status'] as String?);
  }

  Future<void> _edit(ReceiptPayload payload) async {
    final actionId = widget.card.actionId;
    if (actionId == null) return;
    final result = await openPage<Json>(context, ReceiptPage(actionId: actionId, payload: payload));
    if (result != null && mounted) {
      setState(() {
        _status = result['status'] as String?;
        _undoId = result['undo_id'] as String?;
      });
    }
  }

  Future<void> _undo(String undoId) async {
    if (await ref.read(changesProvider).undo(undoId) && mounted) {
      setState(() => _undone = true);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final payload = ReceiptPayload.fromJson(widget.card.payload as Json);
    final status = _undone ? 'undone' : (_status ?? widget.card.status);
    final undoId = _undoId ?? widget.card.undoId;
    final totals = draftTotals(payload.toDraft());
    final fix = suggestFix(totals);
    final nonZeroGroups = payload.groups.where((g) => parseAmount(g.amount) > 0).length;
    final saveCount = nonZeroGroups > 0 ? nonZeroGroups : 1;
    final discount = parseAmount(payload.discount);

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(16, 14, 16, 10),
      decoration: BoxDecoration(
        border: Border.all(color: Palette.line, width: 1.5),
        borderRadius: BorderRadius.circular(24),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(payload.shop.isEmpty ? l.t('receipt.photo') : payload.shop, style: Styles.heading),
                    Text('${l.relative(payload.occurredOn)} · ${payload.wallet.name}', style: Styles.small),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              Text(l.money(payload.total), style: Styles.title.copyWith(color: payload.kind == 'income' ? Palette.gainInk : Palette.lossInk)),
            ],
          ),
          if (status == 'pending' && fix != null) ...[
            const SizedBox(height: 10),
            _WarnStrip(
              text: fix.diff < 0
                  ? l.t('receipt.short', {'amount': l.money(formatDecimal(fix.diff.abs()))})
                  : l.t('receipt.over', {'amount': l.money(formatDecimal(fix.diff))}),
              action: l.t('common.edit'),
              onAction: () => _edit(payload),
            ),
          ],
          if (status == 'pending' && payload.duplicate != null) ...[
            const SizedBox(height: 8),
            _WarnStrip(
              text: l.t('receipt.duplicate', {'amount': l.money(payload.duplicate!.amount), 'date': l.relative(payload.duplicate!.occurredOn)}),
              action: l.t('common.view'),
              onAction: () => openPage<void>(
                context,
                TransactionsPage(
                  initial: TransactionFilter(from: payload.duplicate!.occurredOn, to: payload.duplicate!.occurredOn, kind: payload.kind),
                ),
              ),
            ),
          ],
          const SizedBox(height: 10),
          for (final group in payload.groups) _GroupRow(group: group, l: l),
          if (discount > 0)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(l.t('receipt.afterDiscount', {'amount': l.money(payload.discount)}), style: Styles.small),
            ),
          if (status == 'pending') ...[
            const SizedBox(height: 12),
            Row(
              children: [
                Expanded(child: MainButton(l.t('receipt.save', {'count': saveCount}), height: 46, onPressed: _saveDirect)),
                const SizedBox(width: 8),
                MainButton(l.t('common.edit'), kind: ButtonKind.soft, height: 46, onPressed: () => _edit(payload)),
                const SizedBox(width: 4),
                IconAction(LineIcon.x, label: l.t('ai.skip'), color: Palette.muted, onPressed: _skip),
              ],
            ),
          ] else
            _SettledRow(status: status, undoId: undoId, onUndo: undoId == null ? null : () => _undo(undoId)),
        ],
      ),
    );
  }
}

class _WarnStrip extends StatelessWidget {
  const _WarnStrip({required this.text, required this.action, required this.onAction});

  final String text;
  final String action;
  final VoidCallback onAction;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
    decoration: BoxDecoration(
      color: Palette.near.withValues(alpha: 0.12),
      border: Border.all(color: Palette.near),
      borderRadius: BorderRadius.circular(14),
    ),
    child: Row(
      children: [
        const Line(LineIcon.circleAlert, size: 15, color: Palette.nearInk),
        const SizedBox(width: 6),
        Expanded(
          child: Text(
            text,
            style: Styles.small.copyWith(color: Palette.nearInk, fontWeight: FontWeight.w600),
          ),
        ),
        TextButton(
          style: TextButton.styleFrom(visualDensity: VisualDensity.compact),
          onPressed: onAction,
          child: Text(action),
        ),
      ],
    ),
  );
}

class _GroupRow extends StatelessWidget {
  const _GroupRow({required this.group, required this.l});

  final ReceiptGroup group;
  final L10n l;

  @override
  Widget build(BuildContext context) {
    final uncat = group.category == null;
    return Container(
      margin: const EdgeInsets.only(bottom: 6),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: uncat ? Palette.near.withValues(alpha: 0.08) : Palette.card,
        border: uncat ? Border.all(color: Palette.near) : null,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Row(
        children: [
          if (group.category != null)
            Tile(group.category!.icon, color: group.category!.color, size: 34)
          else
            Container(
              width: 34,
              height: 34,
              decoration: BoxDecoration(color: Palette.near.withValues(alpha: 0.18), borderRadius: BorderRadius.circular(10)),
              child: const Center(child: Line(LineIcon.tag, size: 16, color: Palette.nearInk)),
            ),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(group.category?.name ?? l.t('common.uncategorized'), style: Styles.body),
                Text(group.names.join(', '), style: Styles.small, maxLines: 1, overflow: TextOverflow.ellipsis),
              ],
            ),
          ),
          const SizedBox(width: 8),
          Text(l.money(group.amount), style: Styles.strong),
        ],
      ),
    );
  }
}

class _SettledRow extends ConsumerWidget {
  const _SettledRow({required this.status, required this.undoId, required this.onUndo});

  final String? status;
  final String? undoId;
  final VoidCallback? onUndo;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final (icon, key, muted) = switch (status) {
      'done' => (LineIcon.check, 'ai.saved', false),
      'undone' => (LineIcon.undo2, 'ai.undone', true),
      'cancelled' => (LineIcon.x, 'ai.kept', true),
      _ => (LineIcon.x, 'ai.expired', true),
    };
    final color = muted ? Palette.muted : Palette.brand;
    return Container(
      margin: const EdgeInsets.only(top: 8),
      constraints: const BoxConstraints(minHeight: 44),
      decoration: const BoxDecoration(
        border: Border(top: BorderSide(color: Palette.line)),
      ),
      child: Row(
        children: [
          Line(icon, size: 17, color: color, width: 2.4),
          const SizedBox(width: 8),
          Expanded(
            child: Text(l.t(key), style: Styles.section.copyWith(fontSize: 13.5, color: color)),
          ),
          if (status == 'done' && undoId != null && onUndo != null) TextButton(onPressed: onUndo, child: Text(l.t('common.undo'))),
        ],
      ),
    );
  }
}
