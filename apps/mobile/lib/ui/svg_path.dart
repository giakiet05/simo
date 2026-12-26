import 'package:flutter/painting.dart';

final _paths = <String, Path>{};

/// Converts SVG path data to a [Path]. Results are kept, because icons repeat a lot.
Path svgPath(String data) => _paths[data] ??= _Parser(data).parse();

/// Reads the path commands M L H V C S Q A Z in absolute and relative form.
class _Parser {
  _Parser(this.data);

  final String data;
  final Path path = Path();
  int position = 0;
  Offset current = Offset.zero;
  Offset start = Offset.zero;

  /// Last control point, which the S command mirrors.
  Offset? control;

  Path parse() {
    var command = '';
    while (_skip()) {
      final char = data[position];
      if (RegExp('[a-zA-Z]').hasMatch(char)) {
        command = char;
        position++;
        if (command == 'z' || command == 'Z') {
          path.close();
          current = start;
          continue;
        }
      }
      _apply(command);
      // Numbers that follow a move without a new command are lines.
      if (command == 'm') command = 'l';
      if (command == 'M') command = 'L';
    }
    return path;
  }

  void _apply(String command) {
    final from = command == command.toLowerCase() ? current : Offset.zero;
    Offset? nextControl;
    switch (command.toUpperCase()) {
      case 'M':
        current = _point(from);
        start = current;
        path.moveTo(current.dx, current.dy);
      case 'L':
        _lineTo(_point(from));
      case 'H':
        _lineTo(Offset(_number() + from.dx, current.dy));
      case 'V':
        _lineTo(Offset(current.dx, _number() + from.dy));
      case 'C':
        nextControl = _cubic(_point(from), from);
      case 'S':
        nextControl = _cubic(control == null ? current : current * 2 - control!, from);
      case 'Q':
        final middle = _point(from);
        current = _point(from);
        path.quadraticBezierTo(middle.dx, middle.dy, current.dx, current.dy);
      case 'A':
        final radius = Radius.elliptical(_number(), _number());
        final rotation = _number();
        final large = _flag();
        final clockwise = _flag();
        current = _point(from);
        path.arcToPoint(current, radius: radius, rotation: rotation, largeArc: large, clockwise: clockwise);
      default:
        throw FormatException('Unknown path command "$command"', data, position);
    }
    control = nextControl;
  }

  void _lineTo(Offset point) {
    current = point;
    path.lineTo(point.dx, point.dy);
  }

  Offset _cubic(Offset first, Offset from) {
    final second = _point(from);
    current = _point(from);
    path.cubicTo(first.dx, first.dy, second.dx, second.dy, current.dx, current.dy);
    return second;
  }

  Offset _point(Offset from) => Offset(_number(), _number()) + from;

  /// Moves over separators and reports whether anything is left.
  bool _skip() {
    while (position < data.length && ' ,\n'.contains(data[position])) {
      position++;
    }
    return position < data.length;
  }

  static final _numberPattern = RegExp(r'[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?');

  double _number() {
    _skip();
    final match = _numberPattern.matchAsPrefix(data, position);
    if (match == null) throw FormatException('Expected a number', data, position);
    position = match.end;
    return double.parse(match[0]!);
  }

  /// Reads an arc flag, a single digit that may touch the next number.
  bool _flag() {
    _skip();
    return data[position++] == '1';
  }
}
