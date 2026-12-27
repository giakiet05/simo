import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api.dart';
import '../../core/data.dart';
import '../../core/l10n.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import '../../ui/toast.dart';
import '../transactions/transaction_rows.dart';
import 'allowance.dart';
import 'cards.dart';
import 'chat.dart';
import 'photo.dart';
import 'speech.dart';

const _starters = [
  ('ai.start.record', 'ai.start.recordText', LineIcon.utensils),
  ('ai.start.analyze', 'ai.start.analyzeText', LineIcon.chartNoAxesColumn),
  ('ai.start.debt', 'ai.start.debtText', LineIcon.user),
  ('ai.start.goal', 'ai.start.goalText', LineIcon.target),
];
const _tips = ['ai.tip.1', 'ai.tip.2', 'ai.tip.3', 'ai.tip.4'];
const _maxQuestion = 4000;

/// One continuous conversation with the assistant.
class AssistantPage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const AssistantPage({super.key});

  @override
  ConsumerState<AssistantPage> createState() => _AssistantPageState();
}

class _AssistantPageState extends ConsumerState<AssistantPage> {
  final _text = TextEditingController();
  final _search = TextEditingController();
  final _scroll = ScrollController();
  bool _searching = false;
  String _query = '';
  Uint8List? _pendingPhoto;
  Timer? _typing;
  Timer? _poll;
  Timer? _reset;

  L10n get _l => ref.read(l10nProvider);

  @override
  void initState() {
    super.initState();
    unawaited(_recoverLostPhoto());
  }

  Future<void> _recoverLostPhoto() async {
    try {
      final bytes = await ref.read(photoPickerProvider).retrieveLost();
      if (bytes != null && mounted) setState(() => _pendingPhoto = bytes);
    } on Exception {
      // Ignore platforms that do not support lost-data recovery.
    }
  }

  @override
  void dispose() {
    _typing?.cancel();
    _poll?.cancel();
    _reset?.cancel();
    _text.dispose();
    _search.dispose();
    _scroll.dispose();
    super.dispose();
  }

  void _send(String question, {Uint8List? image}) {
    final trimmed = question.trim();
    if ((trimmed.isEmpty && image == null) || ref.read(chatProvider.notifier).isRunning) return;
    _closeSearch();
    _text.clear();
    if (image != null) setState(() => _pendingPhoto = null);
    if (_scroll.hasClients) _scroll.jumpTo(0);
    ref.read(chatProvider.notifier).ask(trimmed, image: image);
  }

  Future<void> _pickPhoto() async {
    FocusScope.of(context).unfocus();
    try {
      final bytes = await askPhotoSource(context, ref);
      if (bytes != null && mounted) setState(() => _pendingPhoto = bytes);
    } on Exception {
      if (mounted) ref.read(toastProvider.notifier).show(Toast(_l.t('receipt.badPhoto'), isError: true));
    }
  }

  void _closeSearch() {
    _typing?.cancel();
    _search.clear();
    setState(() {
      _searching = false;
      _query = '';
    });
  }

  Future<void> _clear() async {
    FocusScope.of(context).unfocus();
    final sure = await askSure(context, title: _l.t('ai.clearAsk'), text: _l.t('ai.clearText'), yes: _l.t('common.delete'));
    if (sure && mounted) await ref.read(chatProvider.notifier).clear();
  }

  Future<void> _speak() async {
    FocusScope.of(context).unfocus();
    final words = await askSpeech(context, ref);
    // The words land in the box, so a misheard amount can be corrected before sending.
    if (words != null && mounted) _text.text = [_text.text.trim(), words].where((part) => part.isNotEmpty).join(' ');
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final live = ref.watch(chatProvider);
    final running = live != null && !live.ended;
    final path = withQuery(messagesPath, {'q': _query});
    final history = ref.pages(path);
    final error = history.error;
    final off = error is ApiError && error.code == 'AI_UNAVAILABLE';
    final messages = [
      for (final message in history.value?.items(ChatMessage.new) ?? const <ChatMessage>[])
        if (live == null || (message.id != live.id && message.replyTo != live.id)) message,
    ];
    // An answer started earlier or on another device keeps running on the server.
    _poll?.cancel();
    if (!running && messages.any((message) => message.status == 'running')) {
      _poll = Timer(const Duration(seconds: 2), () => ref.invalidate(pagesProvider(path)));
    }
    // Search results do not carry it, so it always comes from the whole conversation.
    final allowance = Allowance.of(ref.pages(messagesPath).value?.pages.firstOrNull?['allowance']);
    _reset?.cancel();
    // Midnight gives a new allowance, also to a screen that stays open.
    if (allowance != null) _reset = Timer(allowance.wait, () => setState(() {}));
    return PopScope(
      canPop: !_searching,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _closeSearch();
      },
      child: SheetPage(
        titleBar: SizedBox(
          height: 52,
          child: Row(
            children: [
              if (_searching)
                Expanded(
                  child: HeaderSearch(
                    controller: _search,
                    hint: l.t('ai.search'),
                    closeLabel: l.t('common.close'),
                    onClose: _closeSearch,
                    onChanged: (text) {
                      _typing?.cancel();
                      _typing = Timer(const Duration(milliseconds: 300), () => setState(() => _query = text.trim()));
                    },
                  ),
                )
              else ...[
                Transform.translate(
                  offset: const Offset(-12, 0),
                  child: IconAction(LineIcon.chevronLeft, label: l.t('common.back'), onPressed: () => Navigator.pop(context)),
                ),
                Expanded(
                  child: Text(l.t('nav.assistant'), style: Styles.title.copyWith(color: Colors.white)),
                ),
                if (!off) ...[
                  if (allowance != null) AllowanceButton(allowance),
                  IconAction(LineIcon.search, label: l.t('ai.search'), onPressed: () => setState(() => _searching = true)),
                  if (messages.isNotEmpty || live != null) IconAction(LineIcon.trash, label: l.t('ai.clear'), onPressed: running ? null : _clear),
                ],
              ],
            ],
          ),
        ),
        body: off
            ? Empty(l.t('ai.off'))
            : Column(
                children: [
                  const Padding(padding: EdgeInsets.fromLTRB(16, 12, 16, 0), child: OfflineBanner()),
                  Expanded(child: _conversation(l, history, messages, live, path)),
                  if (allowance != null && allowance.isUsedUp && !running)
                    AllowanceUsedUp(allowance)
                  else ...[
                    if (messages.isNotEmpty || live != null) _TipRow(busy: running, onPick: _send),
                    _composer(l, running: running),
                  ],
                ],
              ),
      ),
    );
  }

  Widget _conversation(L10n l, AsyncValue<PageList> history, List<ChatMessage> messages, LiveTurn? live, String path) {
    if (messages.isEmpty && live == null) {
      return ListView(
        padding: const EdgeInsets.fromLTRB(20, 16, 20, 16),
        children: [
          Load(
            history,
            heights: const [60, 160, 60],
            builder: (_) => _query.isEmpty ? _Welcome(onPick: _send) : Empty(l.t('common.empty')),
          ),
        ],
      );
    }
    final offset = live == null ? 0 : 1;
    final more = history.value?.next != null;
    // Null while the assistant still remembers the whole conversation.
    final rememberedFrom = history.value?.pages.firstOrNull?['remembered_from'] as String?;
    // Reversed, so the newest message stays in view while an answer grows.
    return ListView.builder(
      controller: _scroll,
      reverse: true,
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
      itemCount: messages.length + offset + (more ? 1 : 0),
      itemBuilder: (context, index) {
        if (index < offset) return _Live(live!, onAsk: _send);
        if (index - offset == messages.length) return LoadMore(path, key: ValueKey(messages.length));
        final message = messages[index - offset];
        final older = messages.elementAtOrNull(index - offset + 1);
        final day = l.dayOf(message.createdAt);
        final isNewDay = older == null ? !more : l.dayOf(older.createdAt) != day;
        return Column(
          key: ValueKey(message.id),
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (isNewDay) _DayLine(l.dayTitle(day)),
            if (message.id == rememberedFrom) _DayLine(l.t('ai.remembers'), color: Palette.brand),
            if (message.role == 'user')
              _Question(message.content, photo: ref.read(chatProvider.notifier).photoFor(message.id), hasImage: message.hasImage)
            else
              _saved(l, message, busy: live != null && !live.ended),
          ],
        );
      },
    );
  }

  Widget _saved(L10n l, ChatMessage message, {required bool busy}) => _Answer(
    text: message.content,
    cards: message.cards,
    onAsk: _send,
    busy: busy,
    working: message.status == 'running' ? l.t('ai.thinking') : null,
    note: switch (message.status) {
      'failed' => l.t(message.cards.isEmpty ? 'ai.failed' : 'ai.partial'),
      'cancelled' => l.t('ai.stopped'),
      _ => null,
    },
  );

  Widget _composer(L10n l, {required bool running}) => Padding(
    padding: const EdgeInsets.fromLTRB(12, 6, 12, 10),
    child: SafeArea(
      top: false,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (_pendingPhoto case final bytes?)
            Container(
              margin: const EdgeInsets.only(bottom: 8),
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(20)),
              child: Row(
                children: [
                  Stack(
                    clipBehavior: Clip.none,
                    children: [
                      ClipRRect(
                        borderRadius: BorderRadius.circular(12),
                        child: Image.memory(bytes, width: 56, height: 56, fit: BoxFit.cover),
                      ),
                      Positioned(
                        top: -6,
                        right: -6,
                        child: GestureDetector(
                          onTap: () => setState(() => _pendingPhoto = null),
                          child: Semantics(
                            button: true,
                            label: l.t('receipt.remove'),
                            child: Container(
                              width: 22,
                              height: 22,
                              decoration: const BoxDecoration(color: Palette.ink, shape: BoxShape.circle),
                              child: const Center(child: Line(LineIcon.x, size: 13, color: Colors.white, width: 2.4)),
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(width: 10),
                  Expanded(child: Text(l.t('receipt.privacy'), style: Styles.small)),
                ],
              ),
            ),
          Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(
                child: DecoratedBox(
                  decoration: BoxDecoration(color: Palette.card, borderRadius: BorderRadius.circular(26)),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      Expanded(
                        child: TextField(
                          controller: _text,
                          minLines: 1,
                          maxLines: 5,
                          maxLength: _maxQuestion,
                          textCapitalization: TextCapitalization.sentences,
                          style: Styles.body,
                          decoration: InputDecoration(
                            hintText: l.t('ai.placeholder'),
                            hintStyle: Styles.label.copyWith(fontSize: 14),
                            counterText: '',
                            border: InputBorder.none,
                            contentPadding: const EdgeInsets.fromLTRB(18, 14, 4, 14),
                          ),
                        ),
                      ),
                      Padding(
                        padding: const EdgeInsets.only(bottom: 4),
                        child: IconAction(LineIcon.camera, label: l.t('receipt.send'), color: Palette.brand, onPressed: running ? null : _pickPhoto),
                      ),
                      Padding(
                        padding: const EdgeInsets.only(right: 4, bottom: 4),
                        child: IconAction(LineIcon.mic, label: l.t('ai.speak'), color: Palette.brand, onPressed: _speak),
                      ),
                    ],
                  ),
                ),
              ),
              const SizedBox(width: 8),
              if (running)
                _RoundButton(LineIcon.square, label: l.t('ai.stop'), color: Palette.lossInk, onPressed: ref.read(chatProvider.notifier).stop)
              else
                ListenableBuilder(
                  listenable: _text,
                  builder: (context, _) {
                    final canSend = _text.text.trim().isNotEmpty || _pendingPhoto != null;
                    return _RoundButton(
                      LineIcon.arrowUp,
                      label: _l.t('ai.send'),
                      color: Palette.brand,
                      onPressed: canSend ? () => _send(_text.text, image: _pendingPhoto) : null,
                    );
                  },
                ),
            ],
          ),
        ],
      ),
    ),
  );
}

class _RoundButton extends StatelessWidget {
  const _RoundButton(this.icon, {required this.label, required this.color, required this.onPressed});

  final LineIcon icon;
  final String label;
  final Color color;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) => IconButton(
    tooltip: label,
    onPressed: onPressed,
    style: IconButton.styleFrom(backgroundColor: color, disabledBackgroundColor: const Color(0xFFE3E9E8), fixedSize: const Size.square(52)),
    icon: Line(icon, size: 22, width: 2.4, color: onPressed == null ? Palette.muted : Colors.white),
  );
}

class _DayLine extends StatelessWidget {
  const _DayLine(this.text, {this.color});

  final String text;
  final Color? color;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 10),
    child: Row(
      children: [
        Expanded(child: Divider(color: color ?? Palette.line)),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14),
          child: Text(text, style: Styles.small.copyWith(color: color)),
        ),
        Expanded(child: Divider(color: color ?? Palette.line)),
      ],
    ),
  );
}

/// The words of one side of the conversation.
class _Bubble extends StatelessWidget {
  const _Bubble({required this.mine, required this.child});

  final bool mine;
  final Widget child;

  @override
  Widget build(BuildContext context) => Align(
    alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
    child: Container(
      constraints: BoxConstraints(maxWidth: MediaQuery.sizeOf(context).width * 0.82),
      margin: const EdgeInsets.symmetric(vertical: 5),
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
      decoration: BoxDecoration(
        color: mine ? Palette.brand : Palette.card,
        borderRadius: BorderRadius.circular(20)
            .copyWith(bottomRight: mine ? const Radius.circular(6) : null, bottomLeft: mine ? null : const Radius.circular(6)),
      ),
      child: child,
    ),
  );
}

class _Question extends ConsumerWidget {
  const _Question(this.text, {this.photo, this.hasImage = false});

  final String text;
  final Uint8List? photo;
  final bool hasImage;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Align(
      alignment: Alignment.centerRight,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.end,
        children: [
          if (photo != null)
            Padding(
              padding: const EdgeInsets.only(top: 5, bottom: 2),
              child: ClipRRect(
                borderRadius: BorderRadius.circular(18),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxHeight: 220, maxWidth: 220),
                  child: Image.memory(photo!, fit: BoxFit.cover),
                ),
              ),
            )
          else if (hasImage)
            Container(
              margin: const EdgeInsets.only(top: 5, bottom: 2),
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
              decoration: BoxDecoration(color: Palette.soft, borderRadius: BorderRadius.circular(16)),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  const Line(LineIcon.image, size: 15, color: Palette.brand),
                  const SizedBox(width: 6),
                  Text(
                    l.t('receipt.photo'),
                    style: Styles.small.copyWith(color: Palette.brand, fontWeight: FontWeight.w600),
                  ),
                ],
              ),
            ),
          if (text.isNotEmpty)
            _Bubble(
              mine: true,
              child: Text(text, style: Styles.body.copyWith(color: Colors.white)),
            ),
        ],
      ),
    );
  }
}

/// Splits **bold** parts from the rest. The assistant is told not to use other formatting.
List<({String text, bool bold})> richParts(String text) => [
  for (final (index, part) in text.split('**').indexed)
    if (part.isNotEmpty) (text: part, bold: index.isOdd),
];

class _Answer extends StatelessWidget {
  const _Answer({required this.text, required this.cards, required this.onAsk, required this.busy, this.note, this.working});

  final String text;
  final List<ChatCard> cards;
  final ValueChanged<String> onAsk;
  final bool busy;
  final String? note;
  final String? working;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      if (text.isNotEmpty)
        _Bubble(
          mine: false,
          child: Text.rich(
            TextSpan(
              style: Styles.body,
              children: [
                for (final part in richParts(text))
                  TextSpan(
                    text: part.text,
                    style: part.bold ? const TextStyle(fontWeight: FontWeight.w600) : null,
                  ),
              ],
            ),
          ),
        ),
      for (final (index, card) in cards.indexed)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 5),
          child: CardView(card, key: ValueKey(card.actionId ?? '${card.type}$index'), onAsk: onAsk, busy: busy),
        ),
      if (working case final working?) _Working(working),
      if (note case final note?)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: Text(note, style: Styles.small),
        ),
    ],
  );
}

class _Working extends StatefulWidget {
  const _Working(this.text);

  final String text;

  @override
  State<_Working> createState() => _WorkingState();
}

class _WorkingState extends State<_Working> with SingleTickerProviderStateMixin {
  late final _shimmer = AnimationController(vsync: this, duration: const Duration(milliseconds: 900), lowerBound: 0.35)..repeat(reverse: true);

  @override
  void dispose() {
    _shimmer.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    child: Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          FadeTransition(
            opacity: _shimmer,
            child: const Line(LineIcon.sparkles, size: 18, color: Palette.brand),
          ),
          const SizedBox(width: 10),
          Text(widget.text, style: Styles.label),
        ],
      ),
    ),
  );
}

class _Live extends ConsumerWidget {
  const _Live(this.turn, {required this.onAsk});

  final LiveTurn turn;
  final ValueChanged<String> onAsk;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final key = 'err.${turn.error}';
    final failure = turn.error == offlineCode ? l.t('net.offline') : (l.has(key) ? l.t(key) : l.t('ai.failed'));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        _Question(turn.question, photo: turn.image, hasImage: turn.image != null),
        _Answer(
          text: turn.text,
          cards: turn.cards,
          onAsk: onAsk,
          busy: !turn.ended,
          working: turn.ended ? null : l.t(stepKey(turn.tool, hasImage: turn.image != null)),
        ),
        if (turn.error != null)
          Semantics(
            liveRegion: true,
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    turn.replyId == null ? '${l.t('ai.notSent')}. $failure' : failure,
                    textAlign: TextAlign.right,
                    style: Styles.section.copyWith(fontSize: 13.5, color: Palette.error),
                  ),
                ),
                TextButton(
                  onPressed: ref.read(chatProvider.notifier).retry,
                  style: TextButton.styleFrom(foregroundColor: Palette.lossInk),
                  child: Text(l.t('common.retry')),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class _TipRow extends ConsumerWidget {
  const _TipRow({required this.busy, required this.onPick});

  final bool busy;
  final ValueChanged<String> onPick;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return SizedBox(
      height: 46,
      child: ListView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 12),
        children: [
          for (final tip in _tips)
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: TextButton(
                onPressed: busy ? null : () => onPick(l.t(tip)),
                style: TextButton.styleFrom(
                  backgroundColor: Palette.soft,
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                  shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(18)),
                ),
                child: Text(l.t(tip), style: const TextStyle(fontSize: 13.5, fontWeight: FontWeight.w500)),
              ),
            ),
        ],
      ),
    );
  }
}

class _Welcome extends ConsumerWidget {
  const _Welcome({required this.onPick});

  final ValueChanged<String> onPick;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Column(
      children: [
        const SizedBox(height: 24),
        Container(
          width: 72,
          height: 72,
          alignment: Alignment.center,
          decoration: const BoxDecoration(shape: BoxShape.circle, color: Palette.soft),
          child: const Line(LineIcon.sparkles, size: 32, color: Palette.brand),
        ),
        const SizedBox(height: 16),
        Text(l.t('ai.hello'), textAlign: TextAlign.center, style: Styles.title),
        const SizedBox(height: 26),
        TileGrid(
          columns: 2,
          gap: 10,
          children: [
            for (final (title, example, icon) in _starters)
              Material(
                color: Palette.card,
                borderRadius: BorderRadius.circular(24),
                clipBehavior: Clip.antiAlias,
                child: InkWell(
                  onTap: () => onPick(l.t(example)),
                  child: Container(
                    constraints: const BoxConstraints(minHeight: 132),
                    padding: const EdgeInsets.all(16),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Line(icon, color: Palette.brand),
                        const SizedBox(height: 8),
                        Text(l.t(title), style: Styles.section),
                        Text(l.t(example), style: Styles.small),
                      ],
                    ),
                  ),
                ),
              ),
          ],
        ),
      ],
    );
  }
}
