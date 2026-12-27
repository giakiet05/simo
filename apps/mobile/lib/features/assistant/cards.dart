import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/theme.dart';
import '../../ui/toast.dart';
import 'card_bodies.dart';
import 'receipt_card.dart';

/// Draws one card of an answer: its content, its state and its buttons.
class CardView extends ConsumerWidget {
  /// Creates the card. [onAsk] sends a new question, for cards with choices.
  const CardView(this.card, {required this.onAsk, required this.busy, super.key});

  /// The card.
  final ChatCard card;

  /// Sends a new question.
  final ValueChanged<String> onAsk;

  /// Whether an answer is arriving.
  final bool busy;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (card.type == 'receipt') return ReceiptCard(card);
    final parts = CardBodies(context, ref, l: ref.watch(l10nProvider), onAsk: onAsk, busy: busy).describe(card);
    if (parts == null) return const SizedBox.shrink();
    if (const {'choices', 'screen', 'export'}.contains(card.type)) return parts.body;
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
      decoration: BoxDecoration(
        border: Border.all(color: Palette.line, width: 1.5),
        borderRadius: BorderRadius.circular(24),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          parts.body,
          if (card.type == 'confirm' || card.type == 'limit_plan')
            _Decision(card)
          else if (parts.saved != null || parts.link != null)
            _Footer(card, parts),
        ],
      ),
    );
  }
}

/// What became of a change, in small words with an icon.
class _Outcome extends StatelessWidget {
  const _Outcome(this.icon, this.text, {this.muted = false});

  final LineIcon icon;
  final String text;
  final bool muted;

  @override
  Widget build(BuildContext context) {
    final color = muted ? Palette.muted : Palette.brand;
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Line(icon, size: 17, color: color, width: 2.4),
        const SizedBox(width: 8),
        Flexible(
          child: Text(text, style: Styles.section.copyWith(fontSize: 13.5, color: color)),
        ),
      ],
    );
  }
}

class _FooterBox extends StatelessWidget {
  const _FooterBox({required this.children});

  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 8),
    constraints: const BoxConstraints(minHeight: 46),
    decoration: const BoxDecoration(
      border: Border(top: BorderSide(color: Palette.line)),
    ),
    child: Row(children: children),
  );
}

class _Footer extends ConsumerStatefulWidget {
  const _Footer(this.card, this.parts);

  final ChatCard card;
  final CardParts parts;

  @override
  ConsumerState<_Footer> createState() => _FooterState();
}

class _FooterState extends ConsumerState<_Footer> {
  bool _undone = false;

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final (:saved, :note, :link, body: _) = widget.parts;
    final reverted = _undone || widget.card.status == 'undone';
    final undoId = widget.card.undoId;
    return _FooterBox(
      children: [
        Expanded(
          child: saved == null
              ? Text(note ?? '', style: Styles.small)
              : Align(
                  alignment: Alignment.centerLeft,
                  child: _Outcome(reverted ? LineIcon.x : LineIcon.check, l.t(reverted ? 'ai.undone' : saved), muted: reverted),
                ),
        ),
        if (saved != null && undoId != null && !reverted)
          TextButton(
            onPressed: () async {
              if (await ref.read(changesProvider).undo(undoId) && mounted) setState(() => _undone = true);
            },
            child: Text(l.t('common.undo')),
          ),
        if (link != null) TextButton(onPressed: link.open, child: Text(link.label)),
      ],
    );
  }
}

/// Buttons of an action that waits for the user, or what became of it.
class _Decision extends ConsumerStatefulWidget {
  const _Decision(this.card);

  final ChatCard card;

  @override
  ConsumerState<_Decision> createState() => _DecisionState();
}

class _DecisionState extends ConsumerState<_Decision> {
  String? _outcome;
  String? _undoId;

  Json get _payload => widget.card.payload as Json;
  bool get _isLimitPlan => widget.card.type == 'limit_plan';
  bool get _removes => !_isLimitPlan && (_payload['operation'] as String).endsWith('delete');
  String get _doneKey => _isLimitPlan ? 'advice.applied' : (_removes ? 'ai.deleted' : 'ai.confirmed');

  Future<void> _undo(String undoId) async {
    if (await ref.read(changesProvider).undo(undoId) && mounted) {
      setState(() {
        _outcome = 'undone';
        _undoId = null;
      });
    }
  }

  Future<void> _decide(String choice) async {
    final l = ref.read(l10nProvider);
    final changes = ref.read(changesProvider);
    final reply = await changes.run((api) => api.post('/ai/actions/${widget.card.actionId}/$choice'));
    if (reply == null) return;
    final result = reply.data as Json;
    final undoId = result['undo_id'] as String?;
    if (mounted) {
      setState(() {
        _outcome = result['status'] as String;
        if (undoId != null) _undoId = undoId;
      });
    }
    if (undoId != null) {
      ref.read(toastProvider.notifier).show(Toast(l.t(_doneKey), action: (label: l.t('common.undo'), run: () => _undo(undoId))));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final status = _outcome ?? widget.card.status;
    final undoId = _undoId ?? widget.card.undoId;
    if (status != 'pending') {
      final (icon, key) = switch (status) {
        'done' => (LineIcon.check, _doneKey),
        'undone' => (LineIcon.x, 'ai.undone'),
        'cancelled' => (LineIcon.x, 'ai.kept'),
        _ => (LineIcon.x, 'ai.expired'),
      };
      final highlight = status == 'done' && _isLimitPlan;
      return _FooterBox(
        children: [
          Expanded(child: _Outcome(icon, l.t(key), muted: !highlight)),
          if (highlight && undoId != null) TextButton(onPressed: () => _undo(undoId), child: Text(l.t('common.undo'))),
        ],
      );
    }
    final count = _isLimitPlan ? 1 : ((_payload['preview'] as Json)['count'] as int? ?? 1);
    final many = !_isLimitPlan && _payload['operation'] == 'transaction_update' && count > 1;
    final primaryLabel = _isLimitPlan
        ? l.t('advice.apply')
        : (_removes ? l.t('common.delete') : (many ? l.t('ai.updateAll', {'count': count}) : l.t('ai.agree')));
    return Padding(
      padding: const EdgeInsets.only(top: 12, bottom: 6),
      child: ButtonRow(
        children: [
          MainButton(l.t(_removes ? 'common.keep' : 'ai.skip'), kind: ButtonKind.soft, height: 48, onPressed: () => _decide('cancel')),
          MainButton(primaryLabel, kind: _removes ? ButtonKind.danger : ButtonKind.primary, height: 48, onPressed: () => _decide('confirm')),
        ],
      ),
    );
  }
}
