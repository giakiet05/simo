import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/formula.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/form.dart';
import '../../ui/glyph.dart';
import '../../ui/keypad.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import '../transactions/transaction_form.dart';

/// Everyone in the debt book.
class DebtsPage extends ConsumerWidget {
  /// Creates the screen.
  const DebtsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final debts = ref.debts;
    final data = debts.value;
    Future<void> add() async {
      final id = await _askName(context, ref);
      if (id != null && context.mounted) await openPage<void>(context, DebtPersonPage(id));
    }

    return SheetPage(
      title: l.t('nav.debts'),
      actions: [IconAction(LineIcon.plus, label: l.t('debt.addPerson'), onPressed: add)],
      header: HeaderPair((l.t('debt.owesMe'), l.short(data?.owedToMe ?? 0)), (l.t('debt.iOwe'), l.short(data?.owedByMe ?? 0)), size: 23),
      children: [
        Load(
          debts,
          heights: const [290],
          builder: (data) => data.items.isEmpty
              ? Empty(
                  l.t('debt.none'),
                  child: MainButton(l.t('debt.addPerson'), icon: LineIcon.plus, onPressed: add),
                )
              : CardBox(children: [for (final person in data.items) _PersonRow(person)]),
        ),
      ],
    );
  }
}

class _PersonRow extends ConsumerWidget {
  const _PersonRow(this.person);

  final DebtPerson person;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final balance = double.parse(person.balance);
    return InkWell(
      onTap: () => openPage<void>(context, DebtPersonPage(person.id)),
      borderRadius: BorderRadius.circular(16),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 12),
        child: Row(
          children: [
            Initial(person.name),
            const SizedBox(width: 14),
            Expanded(
              child: Text(person.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.body),
            ),
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                if (balance != 0)
                  Text(l.money(balance.abs()), style: Styles.amount(l.money(balance.abs()), Styles.strong).copyWith(color: signColor(balance))),
                Text(l.t(balance > 0 ? 'debt.owesMe' : (balance < 0 ? 'debt.iOwe' : 'debt.settled')), style: Styles.small),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// Says whether money is still to come or to go.
String balanceText(String name, double balance, String Function(String, [Map<String, Object>]) t) =>
    balance == 0 ? t('debt.settledWith', {'name': name}) : t(balance > 0 ? 'debt.owesMe' : 'debt.iOwe');

/// Asks for a person's name and saves it. Returns the person's id.
Future<String?> _askName(BuildContext context, WidgetRef ref, {DebtPerson? person}) =>
    showSheet(context, title: ref.read(l10nProvider).t(person == null ? 'debt.addPerson' : 'debt.rename'), builder: (_) => _NameForm(person));

class _NameForm extends ConsumerStatefulWidget {
  const _NameForm(this.person);

  final DebtPerson? person;

  @override
  ConsumerState<_NameForm> createState() => _NameFormState();
}

class _NameFormState extends FormState<_NameForm> {
  late final TextEditingController _name = field(widget.person?.name);

  @override
  String get snapshot => _name.text;

  Future<void> _save() async {
    if (!checkName(_name)) return;
    final name = _name.text.trim();
    final saved = widget.person;
    final reply = await changes.run(
      (api) => saved == null ? api.post('/debt-people', {'id': id, 'name': name}) : api.patch('/debt-people/${saved.id}', {'name': name}),
      done: (_) => l.t('debt.personSaved', {'name': name}),
    );
    if (reply != null) close(saved?.id ?? id);
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      TextBox(
        label: ref.watch(l10nProvider).t('common.name'),
        controller: _name,
        hint: l.t('debt.personPlaceholder'),
        maxLength: 60,
        autofocus: true,
      ),
      const SizedBox(height: 14),
      MainButton(l.t('common.save'), onPressed: _save),
    ],
  );
}

/// One person and the money that went back and forth.
class DebtPersonPage extends ConsumerWidget {
  /// Creates the screen of the person with [id].
  const DebtPersonPage(this.id, {super.key});

  /// Id of the person.
  final String id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final detail = ref.debtPerson(id);
    final person = detail.value;
    final name = person?.name ?? '';
    final balance = double.parse(person?.balance ?? '0');
    Future<void> remove() async {
      final sure = await askSure(
        context,
        title: l.t('debt.deletePersonAsk', {'name': name}),
        text: l.t('debt.deletePersonText'),
        yes: l.t('common.delete'),
      );
      if (!sure) return;
      final reply = await ref
          .read(changesProvider)
          .run((api) => api.delete('/debt-people/$id'), done: (_) => l.t('debt.personDeleted', {'name': name}));
      if (reply != null && context.mounted) Navigator.pop(context);
    }

    void write({DebtEntry? entry, required bool gave}) => showSheet<void>(
      context,
      title: l.t('debt.record'),
      builder: (_) => _EntryForm(person!, entry: entry, gave: gave),
    );

    return SheetPage(
      title: name,
      actions: [
        if (person != null) ...[
          IconAction(
            LineIcon.pencil,
            label: l.t('debt.rename'),
            onPressed: () => _askName(context, ref, person: person),
          ),
          DeleteAction(label: l.t('common.delete'), onPressed: remove),
        ],
      ],
      header: HeaderFigure(balanceText(name, balance, l.t), l.money(balance.abs())),
      bottom: person == null
          ? null
          : ButtonRow(
              children: [
                MainButton(l.t('debt.received'), icon: LineIcon.arrowDown, kind: ButtonKind.soft, onPressed: () => write(gave: false)),
                MainButton(l.t('debt.gave'), icon: LineIcon.arrowUp, onPressed: () => write(gave: true)),
              ],
            ),
      children: [
        SectionTitle(l.t('common.history')),
        Load(
          detail,
          heights: const [160],
          builder: (person) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (person.entries.isEmpty) Empty(l.t('common.empty')),
              for (final entry in person.entries)
                ListRow(
                  leading: _Direction(gave: entry.direction == 'gave'),
                  title: entry.note.isNotEmpty ? entry.note : l.t(entry.direction == 'gave' ? 'debt.gave' : 'debt.received'),
                  detail: [l.date(entry.occurredOn), ?entry.walletName].join(', '),
                  amount: entry.direction == 'gave' ? l.signed(entry.amount) : l.money(-double.parse(entry.amount)),
                  amountColor: signColor(entry.direction == 'gave' ? 1 : -1),
                  onTap: () => write(entry: entry, gave: entry.direction == 'gave'),
                ),
            ],
          ),
        ),
      ],
    );
  }
}

class _Direction extends StatelessWidget {
  const _Direction({required this.gave});

  final bool gave;

  @override
  Widget build(BuildContext context) => Container(
    width: 42,
    height: 42,
    alignment: Alignment.center,
    decoration: BoxDecoration(color: gave ? Palette.soft : Palette.card, borderRadius: BorderRadius.circular(14)),
    child: Line(gave ? LineIcon.arrowUp : LineIcon.arrowDown, size: 20, width: 2.2, color: gave ? Palette.brand : Palette.ink),
  );
}

/// Records money given to or received from a person, showing the balance it leads to.
class _EntryForm extends ConsumerStatefulWidget {
  const _EntryForm(this.person, {required this.entry, required this.gave});

  final DebtPerson person;
  final DebtEntry? entry;
  final bool gave;

  @override
  ConsumerState<_EntryForm> createState() => _EntryFormState();
}

class _EntryFormState extends FormState<_EntryForm> {
  DebtEntry? get _saved => widget.entry;

  late bool _gave = widget.gave;
  late AmountInput _amount;
  late final TextEditingController _note = field(_saved?.note);
  late String _day = _saved?.occurredOn ?? l.today;
  late String? _walletId = _saved == null ? defaultWallet(ref.read(walletsNowProvider))?.id : _saved!.walletId;

  @override
  void prepare() => _amount = AmountInput.saved(_saved?.amount, l.separators);

  @override
  String get snapshot => '';

  Future<void> _save() async {
    if (!checkAmount(_amount)) return;
    final body = {
      'direction': _gave ? 'gave' : 'received',
      'amount': _amount.amount,
      'wallet_id': _walletId,
      'occurred_on': _day,
      'note': _note.text.trim(),
    };
    final reply = await changes.run(
      (api) =>
          _saved == null ? api.post('/debt-people/${widget.person.id}/entries', {'id': id, ...body}) : api.patch('/debt-entries/${_saved!.id}', body),
      done: (_) => l.t('debt.saved'),
    );
    if (reply != null) close();
  }

  Future<void> _delete() async {
    if (!await askSure(context, title: l.t('debt.entryDeleteAsk'), yes: l.t('common.delete'))) return;
    final reply = await changes.run((api) => api.delete('/debt-entries/${_saved!.id}'), done: (_) => l.t('debt.entryDeleted'));
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == _walletId).firstOrNull;
    double signed(bool gave, double amount) => gave ? amount : -amount;
    final before = double.parse(widget.person.balance) - (_saved == null ? 0 : signed(widget.gave, double.parse(_saved!.amount)));
    final after = before + signed(_gave, _amount.value ?? 0);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Segmented(
          options: [(true, l.t('debt.gave')), (false, l.t('debt.received'))],
          value: _gave,
          onChanged: (gave) => setState(() => _gave = gave),
        ),
        const SizedBox(height: 4),
        AmountDisplay(_amount, l: l, size: 32, color: Palette.ink),
        Text(
          '${balanceText(widget.person.name, after, l.t)}${after == 0 ? '' : ' ${l.money(after.abs())}'}',
          textAlign: TextAlign.right,
          style: Styles.section.copyWith(color: signColor(after) ?? Palette.muted, fontWeight: FontWeight.w500),
        ),
        const SizedBox(height: 12),
        Row(
          children: [
            Expanded(
              child: ChipButton(
                leading: Glyph(wallet?.icon ?? 'wallet', color: wallet?.color ?? '#5F6C78'),
                label: wallet?.name ?? _saved?.walletName ?? l.t('debt.noWallet'),
                onTap: () async {
                  final picked = await pickWallet(context, ref, value: _walletId, empty: l.t('debt.noWallet'));
                  if (picked != null) setState(() => _walletId = picked.value);
                },
              ),
            ),
            const SizedBox(width: 8),
            Expanded(
              child: ChipButton(
                leading: const Line(LineIcon.calendar, size: 18, color: Palette.brand),
                label: l.relative(_day),
                onTap: () async {
                  final picked = await pickDay(context, value: _day);
                  if (picked != null) setState(() => _day = picked);
                },
              ),
            ),
          ],
        ),
        const SizedBox(height: 8),
        TextBox(controller: _note, hint: l.t('tx.notePlaceholder'), maxLength: 500),
        if (MediaQuery.viewInsetsOf(context).bottom == 0) ...[
          const SizedBox(height: 8),
          Keypad(input: _amount, onChanged: (amount) => setState(() => _amount = amount), currency: l.currency, keyHeight: 48),
        ],
        const SizedBox(height: 12),
        ButtonRow(
          flex: _saved == null ? const [] : const [1, 2],
          children: [
            if (_saved != null) MainButton(l.t('common.delete'), kind: ButtonKind.danger, onPressed: _delete),
            MainButton(l.t('common.save'), onPressed: _save),
          ],
        ),
      ],
    );
  }
}
