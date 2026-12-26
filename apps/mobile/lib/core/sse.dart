import 'dart:convert';

import 'models.dart';

/// One server-sent event.
typedef ServerEvent = ({String name, Json data});

/// Splits text into server-sent events, whatever the chunk borders are.
Stream<ServerEvent> readEvents(Stream<String> chunks) async* {
  var buffer = '';
  await for (final chunk in chunks) {
    buffer += chunk;
    final blocks = buffer.split('\n\n');
    buffer = blocks.removeLast();
    for (final block in blocks) {
      final lines = block.split('\n');
      String field(String name) => lines.where((line) => line.startsWith('$name: ')).map((line) => line.substring(name.length + 2)).join('\n');
      final data = field('data');
      // Comments such as ": keep-alive" carry no data.
      if (data.isNotEmpty) yield (name: field('event'), data: jsonDecode(data) as Json);
    }
  }
}
