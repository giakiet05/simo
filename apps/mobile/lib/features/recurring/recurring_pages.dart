import 'package:flutter/material.dart' hide FormState;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/days.dart';
import '../../core/formula.dart';
import '../../core/models.dart';
import '../../core/schedule.dart';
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
import '../transactions/transaction_rows.dart';
import 'regular_page.dart';

/// Reads the schedule of a rule.
Schedule scheduleOf(RecurringRule rule) => Schedule(frequency: rule.frequency, every: rule.every, weekdays: rule.weekdays, monthDay: rule.monthDay);

/// Income and spending that repeats.
class RecurringPage extends ConsumerWidget {
  /// Creates the screen.
  const RecurringPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final rules = ref.recurring;
    final regular = ref.regularPayments.value;
    final showRegular = regular != null && (regular.found.isNotEmpty || regular.tracked.isNotEmpty);
    final data = rules.value;
    void add() => openPage<void>(context, const RecurringForm());
    return SheetPage(
      title: l.t('nav.recurring'),
      actions: [IconAction(LineIcon.plus, label: l.t('recurring.add'), onPressed: add)],
      header: HeaderFigure(l.t('recurring.upcoming', {'days': data?.days ?? 30}), l.money(data?.upcomingExpense ?? 0)),
      children: [
        if (showRegular) ...[_RegularBanner(regular), const SizedBox(height: 10)],
        Load(
          rules,
          heights: const [136, 136, 136],
          builder: (data) => data.items.isEmpty
              ? Empty(
                  l.t('recurring.none'),
                  child: MainButton(l.t('recurring.add'), icon: LineIcon.plus, onPressed: add),
                )
              : Column(
                  children: [for (final rule in data.items) Padding(padding: const EdgeInsets.only(bottom: 10), child: _RuleCard(rule))],
                ),
        ),
      ],
    );
  }
}

class _RegularBanner extends ConsumerWidget {
  const _RegularBanner(this.regular);

  final RegularPayments regular;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return Material(
      color: Palette.soft,
      borderRadius: BorderRadius.circular(24),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => openPage<void>(context, const RegularPage()),
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 64),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
            child: Row(
              children: [
                const Line(LineIcon.refreshCw, size: 24, color: Palette.brand),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(l.t('regular.title'), style: Styles.strong),
                      Text(
                        l.t('regular.perYearAmount', {'amount': l.money(regular.yearly)}),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: Styles.small.copyWith(color: const Color(0xFF3D5451)),
                      ),
                    ],
                  ),
                ),
                if (regular.found.isNotEmpty) ...[
                  const SizedBox(width: 8),
                  Container(
                    decoration: BoxDecoration(color: Palette.brand, borderRadius: BorderRadius.circular(10)),
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
                    child: Text(
                      l.t('regular.new', {'count': regular.found.length}),
                      style: Styles.small.copyWith(color: Colors.white, fontWeight: FontWeight.w600),
                    ),
                  ),
                ],
                const SizedBox(width: 8),
                const Line(LineIcon.chevronRight, size: 18, color: Palette.muted),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _RuleCard extends ConsumerWidget {
  const _RuleCard(this.rule);

  final RecurringRule rule;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == rule.walletId).firstOrNull;
    return Material(
      color: Palette.card,
      borderRadius: BorderRadius.circular(24),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: () => openPage<void>(context, RecurringForm(rule: rule)),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 14, 12, 14),
          child: Column(
            children: [
              Row(
                children: [
                  Tile(rule.categoryIcon, color: rule.categoryColor, size: 50),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(rule.name, maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.strong),
                        Row(
                          children: [
                            Glyph(wallet?.icon ?? 'wallet', color: wallet?.color, size: 14),
                            const SizedBox(width: 6),
                            Flexible(
                              child: Text(rule.walletName ?? '', maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.small),
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  Semantics(
                    label: '${rule.name}, ${l.t(rule.isActive ? 'recurring.on' : 'recurring.off')}',
                    child: Toggle(
                      value: rule.isActive,
                      onChanged: (active) => ref.read(changesProvider).run((api) => api.patch('/recurring-rules/${rule.id}', {'is_active': active})),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 10),
              Row(
                crossAxisAlignment: CrossAxisAlignment.end,
                children: [
                  Text(
                    l.flow(rule.kind, rule.amount),
                    style: Styles.amount(
                      l.flow(rule.kind, rule.amount),
                      Styles.title,
                    ).copyWith(fontWeight: FontWeight.w500, color: rule.isActive ? kindColor(rule.kind) : Palette.muted),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.end,
                      children: [
                        Text(scheduleOf(rule).describe(l), textAlign: TextAlign.right, style: Styles.body),
                        if (rule.isActive)
                          Text(
                            rule.runTime != '00:00'
                                ? l.t('recurring.nextOnAt', {'date': l.soon(rule.nextRunOn), 'time': rule.runTime})
                                : l.t('recurring.nextOn', {'date': l.soon(rule.nextRunOn)}),
                            style: Styles.small,
                          ),
                      ],
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

const _frequencies = {'day': 'freq.day', 'week': 'freq.week', 'month': 'freq.month', 'year': 'freq.year'};
const _presets = {
  'freq.everyDay': allWeekdays,
  'freq.weekdays': [1, 2, 3, 4, 5],
  'freq.weekend': [6, 7],
};

/// Asks the server when a schedule runs next, so the form shows what will really happen.
final _previewProvider = FutureProvider.autoDispose.family<String, ({Schedule schedule, String start})>((ref, request) async {
  final reply = await ref.watch(apiProvider).post('/recurring-rules/preview', {...request.schedule.toJson(), 'start_on': request.start});
  return (reply.data as Json)['next_run_on'] as String;
});

/// Adds or edits a recurring rule.
class RecurringForm extends ConsumerStatefulWidget {
  /// Creates the form.
  const RecurringForm({this.rule, this.draft, super.key});

  /// The rule to edit, or null for a new one.
  final RecurringRule? rule;

  /// A detected regular payment used to pre-fill a new rule.
  final RegularPayment? draft;

  @override
  ConsumerState<RecurringForm> createState() => _RecurringFormState();
}

class _RecurringFormState extends FormState<RecurringForm> {
  RecurringRule? get _saved => widget.rule;
  RegularPayment? get _draft => _saved == null ? widget.draft : null;

  late String _kind = _saved?.kind ?? _draft?.kind ?? 'expense';
  late final TextEditingController _name = field(_saved?.name ?? _draft?.name);
  late AmountInput _amount;
  late String? _categoryId = _saved?.categoryId ?? _draft?.categoryId;
  late String? _walletId = _saved?.walletId ?? _draft?.walletId ?? defaultWallet(ref.read(walletsNowProvider))?.id;
  late String _frequency = _saved?.frequency ?? _draft?.frequency ?? 'month';
  late int _every = _saved?.every ?? 1;
  late List<int> _weekdays = _saved?.weekdays ?? (_draft?.frequency == 'week' ? [weekday(_draft!.nextOn)] : allWeekdays);
  late int _monthDay = _saved?.monthDay ?? int.parse((_draft?.nextOn ?? l.today).substring(8));
  late String? _start = _draft?.nextOn;
  late String _runTime = _saved?.runTime ?? '00:00';

  @override
  void prepare() => _amount = AmountInput.saved(_saved?.amount ?? _draft?.amount, l.separators);

  @override
  String get snapshot => [_kind, _name.text, _amount.text, _categoryId, _walletId, _schedule, _start, _runTime].join('|');

  bool get _byWeekday => _frequency == 'week' || (_frequency == 'day' && _every == 1);

  Schedule get _schedule => Schedule(
    frequency: _frequency,
    every: _every,
    weekdays: _byWeekday && !(_frequency == 'day' && _weekdays.length == 7) ? _weekdays : null,
    monthDay: _frequency == 'month' || _frequency == 'year' ? _monthDay : null,
  );

  bool get _rescheduled => _saved == null || _start != null || scheduleOf(_saved!) != _schedule;

  /// The first day the rule may run.
  String get _startOn => _start ?? (_saved != null && _saved!.nextRunOn.compareTo(l.today) >= 0 ? l.today : addDays(l.today, 1));

  void _pickFrequency(String frequency) => setState(() {
    _frequency = frequency;
    _every = 1;
    if (frequency == 'week') _weekdays = [weekday(l.today)];
    if (frequency == 'day') _weekdays = allWeekdays;
  });

  void _toggleDay(int day) {
    final rest = _weekdays.contains(day) ? [..._weekdays.where((item) => item != day)] : ([..._weekdays, day]..sort());
    // At least one day must stay selected.
    if (rest.isNotEmpty) setState(() => _weekdays = rest);
  }

  Future<void> _save() async {
    if (!checkAmount(_amount) || !checkName(_name)) return;
    final body = {
      'kind': _kind,
      'name': _name.text.trim(),
      'amount': _amount.amount,
      'category_id': _categoryId,
      'wallet_id': _walletId,
      'run_time': _runTime,
      if (_rescheduled) ...{..._schedule.toJson(), 'start_on': _startOn},
    };
    final reply = await changes.run(
      (api) => _saved == null ? api.post('/recurring-rules', {'id': id, ...body}) : api.patch('/recurring-rules/${_saved!.id}', body),
      done: (_) => l.t('recurring.saved'),
    );
    if (reply != null) close();
  }

  Future<void> _runNow() async {
    final saved = _saved;
    if (saved == null) return;
    final nextAfter = saved.isActive ? scheduleOf(saved).nextAfterManualRun(saved.nextRunOn, l.today) : saved.nextRunOn;
    final text = !saved.isActive
        ? l.t('recurring.runNowOff', {'amount': l.money(saved.amount)})
        : nextAfter != saved.nextRunOn
            ? l.t('recurring.runNowMove', {
                'amount': l.money(saved.amount),
                'oldDate': l.dayTitle(saved.nextRunOn),
                'newDate': l.dayTitle(nextAfter),
              })
            : l.t('recurring.runNowKeep', {'amount': l.money(saved.amount), 'oldDate': l.dayTitle(saved.nextRunOn)});
    final sure = await askSure(
      context,
      title: l.t('recurring.runNowAsk', {'name': saved.name}),
      text: text,
      yes: l.t('recurring.runNow'),
      no: l.t('common.cancel'),
      danger: false,
    );
    if (!sure) return;
    final reply = await changes.run(
      (api) => api.post('/recurring-rules/${saved.id}/run', {'transaction_id': id}),
      done: (data) => l.t('recurring.ran', {'name': saved.name, 'amount': l.money((data as Json)['amount'] as String)}),
    );
    if (reply != null) close();
  }

  Future<void> _delete() async {
    final sure = await askSure(
      context,
      title: l.t('recurring.deleteAsk', {'name': _saved!.name}),
      text: l.t('recurring.deleteText'),
      yes: l.t('common.delete'),
    );
    if (!sure) return;
    final reply = await changes.run((api) => api.delete('/recurring-rules/${_saved!.id}'), done: (_) => l.t('recurring.deleted'));
    if (reply != null) close();
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final category = ref.watch(categoriesNowProvider(_kind)).where((category) => category.id == _categoryId).firstOrNull;
    final wallet = ref.watch(walletsNowProvider).where((wallet) => wallet.id == _walletId).firstOrNull;
    final next = _rescheduled ? ref.watch(_previewProvider((schedule: _schedule, start: _startOn))).value : _saved!.nextRunOn;
    return guard(
      SheetPage(
        title: l.t(_saved == null ? 'recurring.add' : 'recurring.title'),
        leave: Leave.close,
        actions: [if (_saved != null) DeleteAction(label: l.t('common.delete'), onPressed: _delete)],
        header: AmountHeader(label: l.t('common.amount'), input: _amount, l: l, onChanged: (amount) => setState(() => _amount = amount)),
        bottom: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (_draft != null && next != null)
              Padding(
                padding: const EdgeInsets.only(bottom: 10),
                child: Text(l.t('regular.from', {'date': l.soon(next)}), textAlign: TextAlign.center, style: Styles.small),
              ),
            ButtonRow(
              flex: _saved == null ? const [] : const [5, 8],
              children: [
                if (_saved != null) MainButton(l.t('recurring.runNow'), kind: ButtonKind.soft, onPressed: _runNow),
                MainButton(l.t('common.save'), onPressed: _save),
              ],
            ),
          ],
        ),
        children: [
          Segmented(
            options: kindOptions(l),
            value: _kind,
            onChanged: (kind) => setState(() {
              _kind = kind;
              _categoryId = null;
            }),
          ),
          const SizedBox(height: 14),
          TextBox(label: l.t('common.name'), controller: _name, maxLength: 100),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(
                l.t('common.category'),
                leading: Tile(category?.icon, color: category?.color, size: 32),
                value: category?.name ?? l.t('common.uncategorized'),
                onTap: () async {
                  final picked = await pickCategory(context, ref, kind: _kind, value: _categoryId);
                  if (picked != null) setState(() => _categoryId = picked.value);
                },
              ),
              FieldRow(
                l.t('common.wallet'),
                leading: Tile(wallet?.icon ?? 'wallet', color: wallet?.color ?? '#5F6C78', size: 32),
                value: wallet?.name ?? '',
                onTap: () async {
                  final picked = await pickWallet(context, ref, value: _walletId);
                  if (picked != null) setState(() => _walletId = picked.value);
                },
              ),
            ],
          ),
          const SizedBox(height: 14),
          Row(
            children: [
              Text(l.t('recurring.repeat'), style: Styles.heading),
              const SizedBox(width: 14),
              Expanded(
                child: Text(_schedule.describe(l), textAlign: TextAlign.right, style: Styles.label),
              ),
            ],
          ),
          const SizedBox(height: 8),
          Segmented(
            options: [for (final MapEntry(:key, :value) in _frequencies.entries) (key, l.t(value))],
            value: _frequency,
            onChanged: _pickFrequency,
          ),
          const SizedBox(height: 10),
          if (_frequency == 'day' && _every == 1) ...[
            TileGrid(
              columns: 3,
              children: [
                for (final MapEntry(:key, :value) in _presets.entries)
                  ChoiceChipBox(
                    pale: true,
                    selected: value.join() == _weekdays.join(),
                    onTap: () => setState(() => _weekdays = value),
                    child: Text(l.t(key)),
                  ),
              ],
            ),
            const SizedBox(height: 10),
          ],
          if (_byWeekday) ...[
            TileGrid(
              columns: 7,
              gap: 5,
              children: [
                for (final day in allWeekdays)
                  ChoiceChipBox(height: 48, selected: _weekdays.contains(day), onTap: () => _toggleDay(day), child: Text(l.weekdayName(day))),
              ],
            ),
            const SizedBox(height: 10),
          ],
          if (_frequency == 'month') ...[
            TileGrid(
              columns: 7,
              gap: 2,
              children: [
                for (var day = 1; day <= 31; day++) _MonthDay(day, selected: day == _monthDay, onTap: () => setState(() => _monthDay = day)),
              ],
            ),
            const SizedBox(height: 10),
          ],
          _Stepper(
            label: l.t('recurring.every'),
            text: l.t('freq.${_frequency}s', {'count': _every}),
            value: _every,
            onChanged: (every) => setState(() => _every = every),
          ),
          const SizedBox(height: 14),
          CardBox(
            children: [
              FieldRow(
                l.t('recurring.runTime'),
                value: _runTime,
                onTap: () async {
                  final parts = _runTime.split(':');
                  final initial = TimeOfDay(hour: int.tryParse(parts[0]) ?? 0, minute: int.tryParse(parts[1]) ?? 0);
                  final picked = await showTimePicker(
                    context: context,
                    initialTime: initial,
                    builder: (context, child) => MediaQuery(data: MediaQuery.of(context).copyWith(alwaysUse24HourFormat: true), child: child!),
                  );
                  if (picked == null) return;
                  final hh = picked.hour.toString().padLeft(2, '0');
                  final mm = picked.minute.toString().padLeft(2, '0');
                  setState(() => _runTime = '$hh:$mm');
                },
              ),
              FieldRow(
                l.t('recurring.next'),
                value: next == null ? '–' : l.dayTitle(next),
                onTap: () async {
                  final picked = await pickDay(context, value: next ?? _startOn, first: l.today);
                  if (picked == null) return;
                  setState(() {
                    _start = picked;
                    // Picking a date for a yearly or monthly rule also says on which day it runs.
                    if (_frequency == 'month' || _frequency == 'year') _monthDay = int.parse(picked.substring(8));
                  });
                },
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _MonthDay extends StatelessWidget {
  const _MonthDay(this.day, {required this.selected, required this.onTap});

  final int day;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    selected: selected,
    child: InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: Container(
        height: 44,
        alignment: Alignment.center,
        decoration: BoxDecoration(color: selected ? Palette.brand : null, borderRadius: BorderRadius.circular(16)),
        child: Text(
          '$day',
          style: Styles.body.copyWith(color: selected ? Colors.white : null, fontWeight: selected ? FontWeight.w600 : null),
        ),
      ),
    ),
  );
}

class _Stepper extends StatelessWidget {
  const _Stepper({required this.label, required this.text, required this.value, required this.onChanged});

  final String label;
  final String text;
  final int value;
  final ValueChanged<int> onChanged;

  Widget _button(LineIcon icon, int next) {
    final enabled = next >= 1 && next <= 99;
    return IconButton(
      tooltip: '$label $next',
      onPressed: enabled ? () => onChanged(next) : null,
      style: IconButton.styleFrom(
        backgroundColor: Palette.soft,
        disabledBackgroundColor: const Color(0xFFEAEFEE),
        fixedSize: const Size.square(44),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      ),
      icon: Line(icon, size: 19, width: 2.4, color: enabled ? Palette.brand : const Color(0xFFA9B5B3)),
    );
  }

  @override
  Widget build(BuildContext context) => CardBox(
    padding: const EdgeInsets.fromLTRB(16, 4, 6, 4),
    children: [
      Row(
        children: [
          Expanded(child: Text(label, style: Styles.label)),
          _button(LineIcon.minus, value - 1),
          ConstrainedBox(
            constraints: const BoxConstraints(minWidth: 84),
            child: Text(text, textAlign: TextAlign.center, style: Styles.section),
          ),
          _button(LineIcon.plus, value + 1),
        ],
      ),
    ],
  );
}
