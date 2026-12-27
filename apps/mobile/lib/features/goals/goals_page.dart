import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/days.dart';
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

/// How much of a goal is saved, in percent.
double goalPercent(Goal goal) {
  final target = double.parse(goal.targetAmount);
  return target > 0 ? double.parse(goal.saved) / target * 100 : 0;
}

/// A goal with its progress. [detailed] adds the amounts and the deadline.
class GoalRow extends ConsumerWidget {
  /// Creates the row.
  const GoalRow(this.goal, {this.detailed = false, super.key});

  /// The goal.
  final Goal goal;

  /// Adds the amounts and the deadline.
  final bool detailed;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final percent = goalPercent(goal);
    final full = double.parse(goal.missing) <= 0;
    final due = goal.completedOn != null
        ? l.t('goal.completedOn', {'date': l.date(goal.completedOn!)})
        : (goal.targetDate == null ? '' : l.t('goal.due', {'date': l.date(goal.targetDate!)}));
    return InkWell(
      onTap: () => openPage<void>(context, GoalPage(goal.id)),
      borderRadius: BorderRadius.circular(16),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Row(
          children: [
            Tile(goal.icon, color: goal.color),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          goal.name,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: Styles.section.copyWith(fontWeight: FontWeight.w500),
                        ),
                      ),
                      Text(full ? l.t('goal.full') : '${percent.floor()}%', style: Styles.section.copyWith(color: full ? Palette.brand : null)),
                    ],
                  ),
                  const SizedBox(height: 6),
                  ProgressBar(percent / 100),
                  if (detailed) ...[
                    const SizedBox(height: 5),
                    Row(
                      children: [
                        Expanded(child: Text(l.ratio(goal.saved, goal.targetAmount), style: Styles.small)),
                        Text(due, style: Styles.small),
                      ],
                    ),
                  ],
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Every savings goal.
class GoalsPage extends ConsumerWidget {
  /// Creates the screen.
  const GoalsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final goals = ref.goals;
    final saved = (goals.value ?? const <Goal>[]).fold(0.0, (sum, goal) => sum + double.parse(goal.saved));
    void add() => openPage<void>(context, const GoalForm());
    return SheetPage(
      title: l.t('nav.goals'),
      actions: [IconAction(LineIcon.plus, label: l.t('goal.add'), onPressed: add)],
      header: HeaderFigure(l.t('goal.saved'), l.money(saved)),
      children: [
        Load(
          goals,
          heights: const [260],
          builder: (goals) => goals.isEmpty
              ? Empty(
                  l.t('goal.none'),
                  child: MainButton(l.t('goal.add'), icon: LineIcon.plus, onPressed: add),
                )
              : CardBox(children: [for (final goal in goals) GoalRow(goal, detailed: true)]),
        ),
      ],
    );
  }
}

/// One goal with its history.
class GoalPage extends ConsumerWidget {
  /// Creates the screen of the goal with [id].
  const GoalPage(this.id, {super.key});

  /// Id of the goal.
  final String id;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final detail = ref.goal(id);
    final goal = detail.value;
    Future<void> remove() async {
      final sure = await askSure(
        context,
        title: l.t('goal.deleteAsk', {'name': goal!.name}),
        text: l.t('goal.deleteText'),
        yes: l.t('common.delete'),
      );
      if (!sure) return;
      final reply = await ref.read(changesProvider).run((api) => api.delete('/goals/$id'), done: (_) => l.t('goal.deleted'));
      if (reply != null && context.mounted) Navigator.pop(context);
    }

    return SheetPage(
      title: goal?.name ?? '',
      actions: [
        if (goal != null) ...[
          IconAction(
            LineIcon.pencil,
            label: l.t('goal.edit'),
            onPressed: () => openPage<void>(context, GoalForm(goal: goal)),
          ),
          DeleteAction(label: l.t('common.delete'), onPressed: remove),
        ],
      ],
      bottom: goal == null
          ? null
          : ButtonRow(
              flex: const [5, 8],
              children: [
                MainButton(
                  l.t('goal.withdraw'),
                  kind: ButtonKind.soft,
                  onPressed: double.parse(goal.saved) > 0 ? () => openPage<void>(context, GoalEntryPage(goal, deposit: false)) : null,
                ),
                MainButton(l.t('goal.deposit'), onPressed: () => openPage<void>(context, GoalEntryPage(goal))),
              ],
            ),
      children: [
        Load(
          detail,
          heights: const [184, 160, 120],
          builder: (goal) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Center(
                child: Ring(
                  goalPercent(goal),
                  size: 184,
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text('${goalPercent(goal).floor()}%', style: Styles.hero),
                      Text(l.ratio(goal.saved, goal.targetAmount), style: Styles.label),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 22),
              CardBox(
                children: [
                  FieldRow(l.t('goal.missing'), value: double.parse(goal.missing) > 0 ? l.money(goal.missing) : l.t('goal.full')),
                  if (goal.targetDate case final date?) FieldRow(l.t('goal.deadline'), value: l.date(date)),
                  if (goal.monthlyNeeded case final needed? when double.parse(goal.missing) > 0)
                    FieldRow(l.t('goal.monthly'), value: l.money(needed)),
                  if (goal.note.isNotEmpty) FieldRow(l.t('common.note'), value: goal.note),
                ],
              ),
              const SizedBox(height: 14),
              SectionTitle(l.t('common.history')),
              if (goal.entries.isEmpty) Empty(l.t('common.empty')),
              for (final entry in goal.entries) _EntryRow(entry),
            ],
          ),
        ),
      ],
    );
  }
}

class _EntryRow extends ConsumerWidget {
  const _EntryRow(this.entry);

  final GoalEntry entry;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final deposit = entry.direction == 'deposit';
    Future<void> remove() async {
      if (!await askSure(context, title: l.t('goal.entryDeleteAsk'), yes: l.t('common.delete'))) return;
      await ref.read(changesProvider).run((api) => api.delete('/goal-entries/${entry.id}'), done: (_) => l.t('goal.entryDeleted'));
    }

    return ListRow(
      leading: Tile('money', color: deposit ? '#1F9254' : '#5F6C78'),
      title: entry.note.isNotEmpty ? entry.note : l.t(deposit ? 'goal.deposit' : 'goal.withdrawLong'),
      detail: l.date(entry.occurredOn),
      amount: deposit ? l.signed(entry.amount) : l.money(-double.parse(entry.amount)),
      amountColor: signColor(deposit ? 1 : -1),
      trailing: IconAction(LineIcon.x, label: l.t('common.delete'), size: 18, color: Palette.muted, onPressed: remove),
    );
  }
}

/// Adds or edits a goal.
class GoalForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const GoalForm({this.goal, this.initialName, this.initialTargetAmount, this.initialTargetDate, super.key});

  /// The goal to edit, or null for a new one.
  final Goal? goal;

  /// Prefilled goal name when creating from spending advice.
  final String? initialName;

  /// Prefilled target amount string when creating from spending advice.
  final String? initialTargetAmount;

  /// Prefilled target date (YYYY-MM-DD) when creating from spending advice.
  final String? initialTargetDate;

  @override
  ConsumerState<GoalForm> createState() => _GoalFormState();
}

class _GoalFormState extends FormState<GoalForm> {
  Goal? get _saved => widget.goal;

  late final TextEditingController _name = field(_saved?.name ?? widget.initialName);
  late final TextEditingController _note = field(_saved?.note);
  late Look _look = _saved == null ? (icon: 'shield', color: '#1F9254') : (icon: _saved!.icon, color: _saved!.color);
  late AmountInput _target;
  late bool _open = _saved != null ? _saved!.targetDate == null : (widget.initialName != null && widget.initialTargetDate == null);
  late String _due = _saved?.targetDate ?? widget.initialTargetDate ?? monthRange(addMonths(monthOf(l.today), 6)).to;

  @override
  void prepare() => _target = AmountInput.saved(_saved?.targetAmount ?? widget.initialTargetAmount, l.separators, max: maxBalance);

  @override
  String get snapshot => [_name.text, _note.text, _look, _target.text, _open, _due].join('|');

  Future<void> _save() async {
    if (!checkAmount(_target) || !checkName(_name)) return;
    final body = {
      'name': _name.text.trim(),
      'icon': _look.icon,
      'color': _look.color,
      'target_amount': _target.amount,
      'target_date': _open ? null : _due,
      'note': _note.text.trim(),
    };
    final reply = await changes.run(
      (api) => _saved == null ? api.post('/goals', {'id': id, ...body}) : api.patch('/goals/${_saved!.id}', body),
      done: (_) => l.t('goal.savedToast'),
    );
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return guard(
      SheetPage(
        title: l.t(_saved == null ? 'goal.add' : 'goal.edit'),
        leave: Leave.close,
        tight: true,
        header: AmountHeader(label: l.t('goal.targetAmount'), input: _target, l: l, onChanged: (amount) => setState(() => _target = amount)),
        bottom: MainButton(l.t('common.save'), onPressed: _save),
        children: [
          NameBox(look: _look, label: l.t('goal.name'), controller: _name, hint: l.t('goal.namePlaceholder')),
          const SizedBox(height: 8),
          CardBox(
            padding: const EdgeInsets.only(left: 16, right: 8),
            children: [
              SizedBox(
                height: 46,
                child: Row(
                  children: [
                    Expanded(
                      child: _open
                          ? Text(l.t('goal.noDeadline'), style: Styles.label)
                          : FieldRow(
                              l.t('goal.deadlineField'),
                              value: l.date(_due),
                              onTap: () async {
                                final picked = await pickDay(context, value: _due, first: l.today);
                                if (picked != null) setState(() => _due = picked);
                              },
                            ),
                    ),
                    const SizedBox(width: 8),
                    Semantics(
                      label: l.t('goal.deadlineField'),
                      child: Toggle(value: !_open, onChanged: (value) => setState(() => _open = !value)),
                    ),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 8),
          TextBox(controller: _note, hint: l.t('common.note'), maxLength: 500),
          const SizedBox(height: 8),
          LookFields(form: 'goal', value: _look, onChanged: (look) => setState(() => _look = look)),
        ],
      ),
    );
  }
}

/// Puts money into a goal or takes it out.
class GoalEntryPage extends ConsumerStatefulWidget {
  /// Creates the form.
  const GoalEntryPage(this.goal, {this.deposit = true, super.key});

  /// The goal.
  final Goal goal;

  /// Whether money goes in at first.
  final bool deposit;

  @override
  ConsumerState<GoalEntryPage> createState() => _GoalEntryPageState();
}

class _GoalEntryPageState extends FormState<GoalEntryPage> {
  late bool _deposit = widget.deposit;
  late AmountInput _amount;
  late String _day = l.today;
  late final TextEditingController _note = field();

  @override
  void prepare() {
    final needed = widget.goal.monthlyNeeded;
    // The amount that keeps the goal on time is the most likely deposit.
    _amount = AmountInput.saved(_deposit && needed != null && double.parse(widget.goal.missing) > 0 ? needed : null, l.separators);
  }

  @override
  String get snapshot => '${_amount.text}|${_note.text}';

  Future<void> _save() async {
    if (!checkAmount(_amount)) return;
    final amount = {'amount': l.money(_amount.value!)};
    final reply = await changes.run(
      (api) => api.post('/goals/${widget.goal.id}/entries', {
        'id': id,
        'direction': _deposit ? 'deposit' : 'withdraw',
        'amount': _amount.amount,
        'occurred_on': _day,
        'note': _note.text.trim(),
      }),
      done: (_) => l.t(_deposit ? 'goal.deposited' : 'goal.withdrawn', amount),
    );
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    return guard(
      SheetPage(
        title: widget.goal.name,
        leave: Leave.close,
        header: AmountHeader(
          autoOpen: true,
          label: l.t('common.amount'),
          input: _amount,
          l: l,
          onChanged: (amount) => setState(() => _amount = amount),
        ),
        bottom: MainButton(l.t('common.save'), onPressed: _save),
        children: [
          Segmented(
            options: [(true, l.t('goal.deposit')), (false, l.t('goal.withdrawLong'))],
            value: _deposit,
            onChanged: (deposit) => setState(() => _deposit = deposit),
          ),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(
                l.t('common.date'),
                value: l.relative(_day),
                onTap: () async {
                  final picked = await pickDay(context, value: _day);
                  if (picked != null) setState(() => _day = picked);
                },
              ),
            ],
          ),
          const SizedBox(height: 14),
          TextBox(label: l.t('common.note'), controller: _note, hint: l.t('common.optional'), maxLength: 500),
        ],
      ),
    );
  }
}
