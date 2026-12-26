import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/changes.dart';
import '../core/data.dart';
import '../core/formula.dart';
import '../core/ids.dart';
import '../core/l10n.dart';
import 'sheet.dart';
import 'toast.dart';

/// Shared behavior of every form: one id per record, and a question before typed data is lost.
abstract class FormState<W extends ConsumerStatefulWidget> extends ConsumerState<W> {
  /// Id of a new record. Saving twice after a lost connection therefore stores it once.
  String id = newId();

  /// Formats of the user. For callbacks; build methods watch the provider instead.
  L10n get l => ref.read(l10nProvider);

  /// Runs changes.
  Changes get changes => ref.read(changesProvider);

  /// Everything the user can change, as text.
  String get snapshot;

  late String _saved;

  /// Whether something was changed.
  bool get isDirty => snapshot != _saved;

  @override
  void initState() {
    super.initState();
    prepare();
    _saved = snapshot;
  }

  /// Sets the first values. Runs before the first [snapshot].
  void prepare() {}

  /// Treats the current values as unchanged.
  void markSaved() => _saved = snapshot;

  /// Creates a text field controller that repaints the form on every change.
  TextEditingController field([String? text]) {
    final controller = TextEditingController(text: text);
    controller.addListener(() {
      if (mounted) setState(() {});
    });
    _controllers.add(controller);
    return controller;
  }

  final _controllers = <TextEditingController>[];

  @override
  void dispose() {
    for (final controller in _controllers) {
      controller.dispose();
    }
    super.dispose();
  }

  /// Shows what is missing. Returns true when [problem] is null.
  bool check(String? problem) {
    if (problem == null) return true;
    ref.read(toastProvider.notifier).error(l.t(problem));
    return false;
  }

  /// Checks that a name was typed.
  bool checkName(TextEditingController name) => check(name.text.trim().isEmpty ? 'err.nameRequired' : null);

  /// Checks an amount that must be above zero.
  bool checkAmount(AmountInput amount) => check(amount.problem);

  /// Closes the form.
  void close([Object? result]) {
    if (mounted) Navigator.pop(context, result);
  }

  /// Asks before leaving with unsaved changes.
  Widget guard(Widget child) => PopScope(
    canPop: !isDirty,
    onPopInvokedWithResult: (didPop, _) async {
      if (didPop) return;
      final leave = await askSure(
        context,
        title: l.t('common.discard'),
        text: l.t('common.discardText'),
        yes: l.t('common.discardYes'),
        no: l.t('common.keepEditing'),
      );
      if (leave) close();
    },
    child: child,
  );
}
