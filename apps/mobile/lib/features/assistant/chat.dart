import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api.dart';
import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/ids.dart';
import '../../core/models.dart';
import '../../core/session.dart';
import '../../core/sse.dart';

/// Path of the conversation.
const messagesPath = '/ai/messages';

/// Error code of a question that never reached the server.
const offlineCode = 'OFFLINE';

/// An answer that is still arriving.
class LiveTurn {
  /// Creates a turn that has just been sent.
  const LiveTurn({
    required this.id,
    required this.question,
    this.replyId,
    this.tool,
    this.text = '',
    this.cards = const [],
    this.ended = false,
    this.error,
  });

  /// Id of the question.
  final String id;

  /// What was asked.
  final String question;

  /// Id of the answer, once the server has accepted the question.
  final String? replyId;

  /// The tool at work.
  final String? tool;

  /// Text so far.
  final String text;

  /// Cards so far.
  final List<ChatCard> cards;

  /// Whether the turn is over.
  final bool ended;

  /// Why it failed, or null.
  final String? error;

  LiveTurn _with({String? replyId, String? tool, String? text, List<ChatCard>? cards, bool? ended, String? error}) => LiveTurn(
    id: id,
    question: question,
    replyId: replyId ?? this.replyId,
    // A tool is only named until something else happens.
    tool: tool,
    text: text ?? this.text,
    cards: cards ?? this.cards,
    ended: ended ?? this.ended,
    error: error ?? this.error,
  );

  /// Applies one event of the stream.
  LiveTurn on(ServerEvent event) => switch (event.name) {
    'started' => _with(replyId: event.data['message_id'] as String),
    'tool_started' => _with(tool: event.data['tool'] as String),
    'text_delta' => _with(text: text + (event.data['text'] as String)),
    'card' || 'confirm_required' => _with(cards: [...cards, ChatCard(event.data)]),
    'done' => _with(ended: true),
    'error' => fail(event.data['code'] as String),
    _ => this,
  };

  /// Ends the turn with an error.
  LiveTurn fail(String code) => _with(ended: true, error: code);

  /// Ends the turn when the stream closed without saying so.
  LiveTurn end() => ended ? this : _with(ended: true);
}

/// Runs one question at a time.
///
/// Leaving the screen only stops listening. The server finishes the answer.
class Chat extends Notifier<LiveTurn?> {
  StreamSubscription<ServerEvent>? _stream;

  @override
  LiveTurn? build() {
    ref.onDispose(() => _stream?.cancel());
    return null;
  }

  /// Whether an answer is arriving.
  bool get isRunning => state != null && !state!.ended;

  /// Sends a question.
  void ask(String question) => _send(LiveTurn(id: newId(), question: question));

  /// Sends the failed question again with the same id, so the server never answers it twice.
  void retry() {
    final turn = state;
    if (turn != null && turn.ended) _send(LiveTurn(id: turn.id, question: turn.question));
  }

  void _send(LiveTurn turn) {
    if (isRunning) return;
    unawaited(_stream?.cancel());
    state = turn;
    _stream = ref
        .read(apiProvider)
        .events('POST', messagesPath, {'id': turn.id, 'content': turn.question})
        .listen(
          (event) => state = state?.on(event),
          onError: (Object error) {
            state = state?.fail(error is ApiError ? error.code : offlineCode);
            unawaited(_finish());
          },
          onDone: () {
            state = state?.end();
            unawaited(_finish());
          },
          cancelOnError: true,
        );
  }

  /// Replaces the finished turn with the saved messages.
  Future<void> _finish() async {
    final id = state?.id;
    // Cards may have changed money, so every screen reloads, this conversation included.
    ref.read(revisionProvider.notifier).bump();
    try {
      final list = await ref.read(pagesProvider(messagesPath).future);
      final saved = list.items(ChatMessage.new).any((message) => message.replyTo == id && message.status != 'running');
      if (saved && ref.mounted && state?.id == id && state!.ended) state = null;
    } on Exception {
      // Without the saved messages the finished turn simply stays on screen.
    }
  }

  /// Deletes the whole conversation, also the copies kept on the phone.
  Future<void> clear() async {
    if (isRunning) return;
    final words = ref.read(l10nProvider).t('ai.cleared');
    final reply = await ref.read(changesProvider).run((api) async {
      final reply = await api.delete(messagesPath);
      await ref.read(cacheProvider).forget(messagesPath);
      return reply;
    }, done: (_) => words);
    if (reply != null && ref.mounted) state = null;
  }

  /// Asks the server to stop the current answer.
  Future<void> stop() async {
    final replyId = state?.replyId;
    if (replyId != null) await ref.read(changesProvider).run((api) => api.post('$messagesPath/$replyId/stop'));
  }
}

/// Provides the running question.
final chatProvider = NotifierProvider.autoDispose<Chat, LiveTurn?>(Chat.new);

final _analysis = RegExp(r'^stats_|_(forecast|anomalies|detect|plan|simulate)$|^calculate$');

/// Says in general words what a tool does, as a key of the dictionaries.
String stepKey(String? tool) {
  if (tool == null) return 'ai.thinking';
  if (tool.endsWith('_view')) return 'ai.step.view';
  return _analysis.hasMatch(tool) ? 'ai.step.analyze' : 'ai.step.write';
}
