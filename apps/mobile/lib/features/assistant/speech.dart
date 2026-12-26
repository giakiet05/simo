import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:speech_to_text/speech_to_text.dart';

import '../../core/data.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import '../../ui/toast.dart';

/// Listens until the user is done and returns the words, or null when cancelled or not heard.
Future<String?> askSpeech(BuildContext context, WidgetRef ref) async {
  final l = ref.read(l10nProvider);
  final toasts = ref.read(toastProvider.notifier);
  final speech = SpeechToText();
  final problem = ValueNotifier<bool>(false);
  final ready = await speech.initialize(onError: (_) => problem.value = true);
  if (!ready) {
    toasts.error(l.t('ai.micDenied'));
    return null;
  }
  if (!context.mounted) return null;
  final words = await showSheet<String>(context, title: l.t('ai.listening'), builder: (_) => _Listening(speech, problem));
  await speech.cancel();
  if (words == null) return null;
  if (words.trim().isEmpty) {
    toasts.error(l.t('ai.notHeard'));
    return null;
  }
  return words.trim();
}

class _Listening extends ConsumerStatefulWidget {
  const _Listening(this.speech, this.problem);

  final SpeechToText speech;
  final ValueNotifier<bool> problem;

  @override
  ConsumerState<_Listening> createState() => _ListeningState();
}

class _ListeningState extends ConsumerState<_Listening> {
  String _words = '';

  @override
  void initState() {
    super.initState();
    widget.problem.addListener(_close);
    final vietnamese = ref.read(l10nProvider).language == 'vi';
    unawaited(
      widget.speech.listen(
        onResult: (result) {
          if (!mounted) return;
          setState(() => _words = result.recognizedWords);
          if (result.finalResult) _close();
        },
        listenOptions: SpeechListenOptions(
          localeId: vietnamese ? 'vi_VN' : 'en_US',
          pauseFor: const Duration(seconds: 3),
          listenFor: const Duration(minutes: 1),
          cancelOnError: true,
        ),
      ),
    );
  }

  @override
  void dispose() {
    widget.problem.removeListener(_close);
    super.dispose();
  }

  /// Returns the words once, even when the phone reports the end twice.
  void _close() {
    if (mounted && (ModalRoute.of(context)?.isCurrent ?? false)) Navigator.pop(context, _words);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(
          child: Container(
            width: 84,
            height: 84,
            alignment: Alignment.center,
            decoration: const BoxDecoration(shape: BoxShape.circle, color: Palette.brand),
            child: const Line(LineIcon.mic, size: 36, color: Colors.white),
          ),
        ),
        const SizedBox(height: 18),
        ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 56),
          child: Text(_words, textAlign: TextAlign.center, style: Styles.heading),
        ),
        const SizedBox(height: 18),
        ButtonRow(
          children: [
            MainButton(l.t('common.cancel'), kind: ButtonKind.soft, onPressed: () => Navigator.pop(context)),
            MainButton(l.t('common.done'), onPressed: _close),
          ],
        ),
      ],
    );
  }
}
