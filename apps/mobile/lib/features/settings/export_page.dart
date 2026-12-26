import 'dart:typed_data';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:share_plus/share_plus.dart';

import '../../core/api.dart';
import '../../core/data.dart';
import '../../core/days.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/theme.dart';
import '../../ui/toast.dart';
import '../transactions/filter.dart';

const _formats = {
  'xlsx': ('Excel', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'),
  'pdf': ('PDF', 'application/pdf'),
  'csv': ('CSV', 'text/csv'),
};

/// Returns the name people know a file format by.
String formatName(String format) => _formats[format]?.$1 ?? format.toUpperCase();

/// Hands a file to another app. Tests replace it.
final shareFileProvider = Provider<Future<void> Function(Uint8List bytes, String name, String type)>(
  (ref) => (bytes, name, type) async {
    await SharePlus.instance.share(
      ShareParams(
        files: [XFile.fromData(bytes, mimeType: type, name: name)],
        fileNameOverrides: [name],
      ),
    );
  },
);

/// Downloads an export and offers it to the other apps of the phone.
Future<void> exportFile(WidgetRef ref, {required String format, String? from, String? to}) async {
  final l = ref.read(l10nProvider);
  final toasts = ref.read(toastProvider.notifier);
  final share = ref.read(shareFileProvider);
  try {
    final bytes = await ref.read(apiProvider).download(withQuery('/exports', {'format': format, 'from': from, 'to': to}));
    final name = ['simo', ?from, ?to].join('_');
    await share(bytes, '$name.$format', _formats[format]?.$2 ?? 'application/octet-stream');
  } on ApiError {
    toasts.error(l.t('settings.exportFailed'));
  } on OfflineError {
    toasts.error(l.t('settings.exportFailed'));
  }
}

/// Chooses what to export.
class ExportPage extends ConsumerStatefulWidget {
  /// Creates the screen.
  const ExportPage({super.key});

  @override
  ConsumerState<ExportPage> createState() => _ExportPageState();
}

class _ExportPageState extends ConsumerState<ExportPage> {
  Period _period = Period.thisMonth;
  String _format = _formats.keys.first;
  late String _from;
  late String _to;

  @override
  void initState() {
    super.initState();
    final month = monthRange(monthOf(ref.read(l10nProvider).today));
    _from = month.from;
    _to = month.to;
  }

  Future<void> _export() async {
    final l = ref.read(l10nProvider);
    if (_period == Period.custom && _from.compareTo(_to) > 0) return ref.read(toastProvider.notifier).error(l.t('err.dateOrder'));
    final range = _period == Period.custom ? (from: _from, to: _to) : _period.range(l.today);
    await exportFile(ref, format: _format, from: range?.from, to: range?.to);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    Widget day(String label, String value, ValueChanged<String> onChanged) => FieldRow(
      label,
      value: l.date(value),
      onTap: () async {
        final picked = await pickDay(context, value: value);
        if (picked != null) setState(() => onChanged(picked));
      },
    );
    return SheetPage(
      title: l.t('settings.export'),
      bottom: MainButton(l.t('settings.exportFile'), icon: LineIcon.download, onPressed: _export),
      children: [
        Text(l.t('settings.period'), style: Styles.heading),
        const SizedBox(height: 10),
        PeriodGrid(
          periods: const [Period.thisMonth, Period.lastMonth, Period.thisYear, Period.allTime, Period.custom],
          value: _period,
          onChanged: (period) => setState(() => _period = period),
        ),
        if (_period == Period.custom) ...[
          const SizedBox(height: 12),
          CardBox(children: [day(l.t('common.from'), _from, (value) => _from = value), day(l.t('common.to'), _to, (value) => _to = value)]),
        ],
        const SizedBox(height: 22),
        Text(l.t('settings.format'), style: Styles.heading),
        const SizedBox(height: 10),
        Segmented(
          options: [for (final format in _formats.keys) (format, formatName(format))],
          value: _format,
          onChanged: (format) => setState(() => _format = format),
        ),
      ],
    );
  }
}
