import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/changes.dart';
import '../../core/data.dart';
import '../../core/ids.dart';
import '../../core/models.dart';
import '../../ui/controls.dart';
import '../../ui/layout.dart';
import '../../ui/line_icon.dart';
import '../../ui/sheet.dart';
import '../../ui/theme.dart';
import '../assistant/assistant_page.dart';

/// Lists and edits facts the AI assistant remembers across chats.
class MemoriesPage extends ConsumerWidget {
  /// Creates the screen.
  const MemoriesPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = ref.watch(l10nProvider);
    final memories = ref.memories;

    return SheetPage(
      title: l.t('memory.title'),
      actions: [IconAction(LineIcon.plus, label: l.t('memory.add'), onPressed: () => _openEditor(context, ref, null))],
      children: [
        Load(
          memories,
          heights: const [220],
          builder: (list) {
            if (list.items.isEmpty) {
              return Padding(
                padding: const EdgeInsets.fromLTRB(24, 96, 24, 40),
                child: Column(
                  children: [
                    Container(
                      width: 76,
                      height: 76,
                      decoration: BoxDecoration(color: Palette.soft, borderRadius: BorderRadius.circular(26)),
                      alignment: Alignment.center,
                      child: const Line(LineIcon.bookmark, size: 36, color: Palette.brand),
                    ),
                    const SizedBox(height: 14),
                    Text(l.t('memory.empty'), style: Styles.title, textAlign: TextAlign.center),
                    const SizedBox(height: 8),
                    Text(l.t('memory.example'), style: Styles.label.copyWith(height: 1.5), textAlign: TextAlign.center),
                    const SizedBox(height: 18),
                    MainButton(l.t('memory.open'), kind: ButtonKind.soft, onPressed: () => openPage<void>(context, const AssistantPage())),
                  ],
                ),
              );
            }
            return CardBox(
              children: [
                for (final (index, item) in list.items.indexed)
                  InkWell(
                    onTap: () => _openEditor(context, ref, item),
                    child: Container(
                      constraints: const BoxConstraints(minHeight: 58),
                      padding: const EdgeInsets.symmetric(vertical: 10),
                      decoration: index == 0
                          ? null
                          : const BoxDecoration(
                              border: Border(top: BorderSide(color: Palette.line)),
                            ),
                      child: Row(
                        children: [
                          Expanded(child: Text(item.content, style: Styles.body.copyWith(height: 1.4))),
                          const SizedBox(width: 12),
                          const Line(LineIcon.chevronRight, size: 18, color: Palette.muted),
                        ],
                      ),
                    ),
                  ),
              ],
            );
          },
        ),
      ],
    );
  }
}

/// Opens the bottom sheet to add, edit, or delete one memory.
Future<void> _openEditor(BuildContext context, WidgetRef ref, Memory? item) {
  final l = ref.read(l10nProvider);
  final changes = ref.read(changesProvider);
  return showSheet<void>(
    context,
    title: item == null ? l.t('memory.add') : l.t('memory.edit'),
    actions: [
      if (item != null)
        IconAction(
          LineIcon.trash,
          label: l.t('common.delete'),
          color: Palette.ink,
          onPressed: () async {
            final reply = await changes.run((api) => api.delete('/ai/memories/${item.id}'), done: (_) => l.t('memory.deleted'));
            if (reply != null && context.mounted) Navigator.pop(context);
          },
        ),
    ],
    builder: (context) => _MemoryEditor(item: item),
  );
}

class _MemoryEditor extends ConsumerStatefulWidget {
  const _MemoryEditor({required this.item});

  final Memory? item;

  @override
  ConsumerState<_MemoryEditor> createState() => _MemoryEditorState();
}

class _MemoryEditorState extends ConsumerState<_MemoryEditor> {
  late final TextEditingController _controller;

  @override
  void initState() {
    super.initState();
    _controller = TextEditingController(text: widget.item?.content ?? '');
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final content = _controller.text.trim();
    if (content.isEmpty) return;
    final l = ref.read(l10nProvider);
    final changes = ref.read(changesProvider);
    final item = widget.item;
    final reply = item == null
        ? await changes.run((api) => api.post('/ai/memories', {'id': newId(), 'content': content}), done: (_) => l.t('memory.saved'))
        : await changes.run((api) => api.patch('/ai/memories/${item.id}', {'content': content}), done: (_) => l.t('memory.saved'));
    if (reply != null && mounted) Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final l = ref.watch(l10nProvider);
    final hasText = _controller.text.trim().isNotEmpty;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SizedBox(height: 8),
        TextField(
          controller: _controller,
          autofocus: true,
          maxLength: 200,
          minLines: 3,
          maxLines: 5,
          onChanged: (_) => setState(() {}),
          buildCounter: (_, {required currentLength, required isFocused, maxLength}) => null,
          style: const TextStyle(fontSize: 15, color: Palette.ink),
          decoration: InputDecoration(
            hintText: l.t('common.content'),
            filled: true,
            fillColor: Palette.card,
            contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
            border: OutlineInputBorder(borderRadius: BorderRadius.circular(18), borderSide: BorderSide.none),
          ),
        ),
        const SizedBox(height: 14),
        MainButton(l.t('common.save'), onPressed: hasText ? _save : null),
      ],
    );
  }
}
