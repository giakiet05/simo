import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/config.dart';
import '../../core/data.dart';
import '../../core/session.dart';
import '../../core/update.dart';
import '../../ui/controls.dart';
import '../../ui/glyph.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/pickers.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import '../notices/notices_page.dart';
import '../overview/overview_page.dart';
import 'export_page.dart';
import 'memories_page.dart';

const _languages = {'vi': 'Tiếng Việt', 'en': 'English'};
const _currencies = ['VND', 'USD', 'EUR', 'JPY', 'KRW', 'GBP', 'AUD', 'SGD', 'THB', 'CNY'];

/// Preferences, data and the account.
class SettingsPage extends ConsumerWidget {
  /// Creates the screen.
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final profile = ref.profile;
    final memories = ref.memories;
    final changes = ref.read(changesProvider);
    Future<void> change(String field, String title, String value, Map<String, String> options) async {
      final picked = await pickOption(
        context,
        title: title,
        value: value,
        options: [for (final MapEntry(:key, value: label) in options.entries) (value: key, label: label, detail: null, leading: null)],
      );
      if (picked != null && picked.value != value) await changes.run((api) => api.patch('/me', {field: picked.value}));
    }

    Future<void> wipe() async {
      final sure = await askSure(
        context,
        title: l.t('settings.wipeAsk'),
        text: l.t('settings.wipeText'),
        yes: l.t('common.delete'),
        word: l.t('settings.wipeWord'),
      );
      if (!sure) return;
      final reply = await changes.run((api) => api.post('/me/wipe', {'confirm': 'DELETE'}), done: (_) => l.t('settings.wiped'));
      if (reply == null) return;
      await ref.read(cacheProvider).clear();
      if (context.mounted) Navigator.pop(context);
    }

    return SheetPage(
      title: l.t('nav.settings'),
      header: Row(
        children: [
          Avatar(profile.value, size: 58),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(profile.value?.displayName ?? '', maxLines: 1, overflow: TextOverflow.ellipsis, style: Styles.title),
                Text(profile.value?.email ?? '', maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 13)),
              ],
            ),
          ),
        ],
      ),
      children: [
        Load(
          profile,
          heights: const [270, 60, 60],
          builder: (profile) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SectionTitle(l.t('settings.app')),
              CardBox(
                children: [
                  FieldRow(l.t('settings.theme'), icon: LineIcon.sun, muted: false, value: l.t('settings.light')),
                  FieldRow(
                    l.t('settings.language'),
                    icon: LineIcon.globe,
                    muted: false,
                    value: _languages[profile.language] ?? profile.language,
                    onTap: () => change('language', l.t('settings.language'), profile.language, _languages),
                  ),
                  FieldRow(
                    l.t('settings.currency'),
                    icon: LineIcon.banknote,
                    muted: false,
                    value: profile.currency,
                    onTap: () => change('currency', l.t('settings.currency'), profile.currency, {
                      for (final currency in {profile.currency, ..._currencies}) currency: currency,
                    }),
                  ),
                  FieldRow(l.t('notices.title'), icon: LineIcon.bell, muted: false, onTap: () => openPage<void>(context, const NoticeSettingsPage())),
                ],
              ),
              if (memories case AsyncData(:final value)) ...[
                const SizedBox(height: 14),
                SectionTitle(l.t('settings.assistant')),
                CardBox(
                  children: [
                    FieldRow(
                      l.t('memory.title'),
                      icon: LineIcon.bookmark,
                      muted: false,
                      value: '${value.items.length}',
                      onTap: () => openPage<void>(context, const MemoriesPage()),
                    ),
                  ],
                ),
              ],
              const SizedBox(height: 14),
              SectionTitle(l.t('settings.data')),
              CardBox(
                children: [
                  FieldRow(l.t('settings.export'), icon: LineIcon.download, muted: false, onTap: () => openPage<void>(context, const ExportPage())),
                ],
              ),
              const SizedBox(height: 14),
              SectionTitle(l.t('settings.other')),
              CardBox(
                children: [
                  FieldRow(
                    l.t('settings.about'),
                    icon: LineIcon.circleAlert,
                    muted: false,
                    value: Config.version,
                    onTap: () => openPage<void>(context, const AboutPage()),
                  ),
                ],
              ),
              const SizedBox(height: 20),
              MainButton(
                l.t('settings.signOut'),
                kind: ButtonKind.soft,
                onPressed: () async {
                  if (await changes.run((api) => api.post('/auth/logout')) != null) await ref.read(sessionProvider.notifier).end();
                },
              ),
              if (profile.canWipe) ...[const SizedBox(height: 10), MainButton(l.t('settings.wipe'), kind: ButtonKind.danger, onPressed: wipe)],
            ],
          ),
        ),
      ],
    );
  }
}

/// The logo and the version.
class AboutPage extends ConsumerWidget {
  /// Creates the screen.
  const AboutPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    return SheetPage(
      title: l.t('settings.about'),
      children: [
        const SizedBox(height: 60),
        const Center(child: Logo(size: 110, onBrand: false)),
        const SizedBox(height: 18),
        const Text('Simo', textAlign: TextAlign.center, style: Styles.hero),
        Text(l.t('app.tagline'), textAlign: TextAlign.center, style: Styles.label),
        const SizedBox(height: 28),
        Text(l.t('settings.versionIs', {'version': Config.version}), textAlign: TextAlign.center, style: Styles.section),
        if (Config.selfUpdate) ...[const SizedBox(height: 24), const _AboutUpdateCard()],
      ],
    );
  }
}

/// Update status and action button shown on the About screen for direct builds.
class _AboutUpdateCard extends ConsumerWidget {
  const _AboutUpdateCard();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final update = ref.watch(updateProvider);
    final controller = ref.read(updateProvider.notifier);
    final percent = (update.progress * 100).round();
    final hasUpdate = update.info != null &&
        (update.phase == UpdatePhase.available || update.phase == UpdatePhase.downloading || update.phase == UpdatePhase.permissionNeeded);

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (update.phase == UpdatePhase.downloading) ...[
          LinearProgressIndicator(value: update.progress > 0 ? update.progress : null, color: Palette.brand, backgroundColor: Palette.soft),
          const SizedBox(height: 10),
          Text(l.t('update.downloading', {'percent': percent}), textAlign: TextAlign.center, style: Styles.small),
        ] else if (hasUpdate) ...[
          Text(l.t('update.available', {'version': update.info!.version}), textAlign: TextAlign.center, style: Styles.strong),
          if (update.phase == UpdatePhase.permissionNeeded) ...[
            const SizedBox(height: 6),
            Text(l.t('update.permission'), textAlign: TextAlign.center, style: Styles.small),
          ],
          const SizedBox(height: 12),
          MainButton(l.t('update.button'), icon: LineIcon.download, onPressed: controller.install),
        ] else ...[
          if (update.phase == UpdatePhase.upToDate)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Text(l.t('update.upToDate'), textAlign: TextAlign.center, style: Styles.small),
            )
          else if (update.phase == UpdatePhase.error)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Text(l.t('update.failed'), textAlign: TextAlign.center, style: Styles.small.copyWith(color: Palette.expense)),
            ),
          MainButton(
            l.t(update.phase == UpdatePhase.checking ? 'update.checking' : 'update.check'),
            kind: ButtonKind.soft,
            onPressed: update.phase == UpdatePhase.checking ? null : () => controller.check(manual: true),
          ),
        ],
      ],
    );
  }
}
