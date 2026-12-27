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
        children: [parts.body, if (card.type == 'confirm') _Decision(card) else if (parts.saved != null || parts.link != null) _Footer(card, parts)],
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

  Json get _payload => widget.card.payload as Json;
  bool get _removes => (_payload['operation'] as String).endsWith('delete');

  Future<void> _decide(String choice) async {
    final l = ref.read(l10nProvider);
    final changes = ref.read(changesProvider);
    final reply = await changes.run((api) => api.post('/ai/actions/${widget.card.actionId}/$choice'));
    if (reply == null) return;
    final result = reply.data as Json;
    if (mounted) setState(() => _outcome = result['status'] as String);
    if (result['undo_id'] case final String undoId) {
      ref
          .read(toastProvider.notifier)
          .show(Toast(l.t(_removes ? 'ai.deleted' : 'ai.confirmed'), action: (label: l.t('common.undo'), run: () => changes.undo(undoId))));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final status = _outcome ?? widget.card.status;
    if (status != 'pending') {
      final (icon, key) = switch (status) {
        'done' => (LineIcon.check, _removes ? 'ai.deleted' : 'ai.confirmed'),
        'undone' => (LineIcon.x, 'ai.undone'),
        'cancelled' => (LineIcon.x, 'ai.kept'),
        _ => (LineIcon.x, 'ai.expired'),
      };
      return _FooterBox(children: [Expanded(child: _Outcome(icon, l.t(key), muted: true))]);
    }
    final count = (_payload['preview'] as Json)['count'] as int? ?? 1;
    final many = _payload['operation'] == 'transaction_update' && count > 1;
    return Padding(
      padding: const EdgeInsets.only(top: 12, bottom: 6),
      child: ButtonRow(
        children: [
          MainButton(l.t(_removes ? 'common.keep' : 'ai.skip'), kind: ButtonKind.soft, height: 48, onPressed: () => _decide('cancel')),
          MainButton(
            _removes ? l.t('common.delete') : (many ? l.t('ai.updateAll', {'count': count}) : l.t('ai.agree')),
            kind: _removes ? ButtonKind.danger : ButtonKind.primary,
            height: 48,
            onPressed: () => _decide('confirm'),
          ),
        ],
      ),
    );
  }
}
