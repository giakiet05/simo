import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/data.dart';
import '../../core/formula.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/form.dart';
import '../../ui/keypad.dart';
import '../../ui/layout.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';

/// Adds or edits a wallet.
class WalletForm extends ConsumerStatefulWidget {
  /// Creates the form. [starter] fills in a cash wallet for a new account.
  const WalletForm({this.wallet, this.starter = false, super.key});

  /// The wallet to edit, or null for a new one.
  final Wallet? wallet;

  /// Whether this is the first wallet.
  final bool starter;

  @override
  ConsumerState<WalletForm> createState() => _WalletFormState();
}

class _WalletFormState extends FormState<WalletForm> {
  Wallet? get _saved => widget.wallet;

  late final TextEditingController _name = field(_saved?.name ?? (widget.starter ? (l.language == 'vi' ? 'Tiền mặt' : 'Cash') : ''));
  late Look _look = _saved != null
      ? (icon: _saved!.icon, color: _saved!.color)
      : (widget.starter ? (icon: 'money', color: '#1F9254') : (icon: 'wallet', color: '#2469D6'));
  late AmountInput _initial;
  late bool _isDefault = _saved?.isDefault ?? false;
  late bool _excluded = _saved?.excludeFromTotal ?? false;

  @override
  void prepare() => _initial = AmountInput.saved(_saved?.initialBalance, l.separators, max: maxBalance);

  @override
  String get snapshot => [_name.text, _look, _initial.text, _isDefault, _excluded].join('|');

  Future<void> _save() async {
    if (!checkName(_name)) return;
    final body = {
      'name': _name.text.trim(),
      'icon': _look.icon,
      'color': _look.color,
      'initial_balance': _initial.amount ?? '0',
      'is_default': _isDefault,
      'exclude_from_total': _excluded,
    };
    final reply = await changes.run(
      (api) => _saved == null ? api.post('/wallets', {'id': id, ...body}) : api.patch('/wallets/${_saved!.id}', body),
      done: (_) => l.t('wallet.saved'),
    );
    if (reply != null) close();
  }

  Future<void> _delete() async {
    final sure = await askSure(
      context,
      title: l.t('wallet.deleteAsk', {'name': _saved!.name}),
      text: l.t('wallet.deleteText'),
      yes: l.t('common.delete'),
    );
    if (!sure) return;
    final reply = await changes.run((api) => api.delete('/wallets/${_saved!.id}'), done: (_) => l.t('wallet.deleted'));
    // The page of the wallet behind this form is gone too.
    if (reply != null && mounted) Navigator.of(context).popUntil((route) => route.isFirst);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return guard(
      SheetPage(
        title: l.t(_saved == null ? 'wallet.add' : 'wallet.edit'),
        leave: Leave.close,
        tight: true,
        actions: [if (_saved != null) DeleteAction(label: l.t('common.delete'), onPressed: _delete)],
        header: AmountHeader(
          label: l.t('wallet.initial'),
          input: _initial,
          l: l,
          optional: true,
          onChanged: (amount) => setState(() => _initial = amount),
        ),
        bottom: MainButton(l.t('common.save'), onPressed: _save),
        children: [
          NameBox(look: _look, label: l.t('wallet.name'), controller: _name, hint: l.t('wallet.namePlaceholder')),
          const SizedBox(height: 10),
          CardBox(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            children: [
              // A default wallet stays the default until another one takes over.
              SwitchRow(
                l.t('wallet.setDefault'),
                value: _isDefault,
                onChanged: _saved?.isDefault ?? false ? null : (value) => setState(() => _isDefault = value),
              ),
              SwitchRow(l.t('wallet.exclude'), value: _excluded, onChanged: (value) => setState(() => _excluded = value)),
            ],
          ),
          const SizedBox(height: 10),
          LookFields(form: 'wallet', value: _look, onChanged: (look) => setState(() => _look = look)),
        ],
      ),
    );
  }
}
