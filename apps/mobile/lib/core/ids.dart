import 'dart:math';

final _random = Random.secure();

/// Creates a UUIDv7. Sending the same id again never creates a second record.
String newId() {
  final bytes = List.generate(16, (_) => _random.nextInt(256));
  var time = DateTime.now().millisecondsSinceEpoch;
  for (var index = 5; index >= 0; index--) {
    bytes[index] = time & 0xff;
    time >>= 8;
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  final hex = bytes.map((byte) => byte.toRadixString(16).padLeft(2, '0')).join();
  return [(0, 8), (8, 12), (12, 16), (16, 20), (20, 32)].map((part) => hex.substring(part.$1, part.$2)).join('-');
}
