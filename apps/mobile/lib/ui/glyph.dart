import 'dart:convert';
import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../core/models.dart';
import 'svg_path.dart';
import 'theme.dart';

typedef _Shape = ({bool fill, String tone, String path});

/// The two-tone icons and colors shared with the web app.
class IconSet {
  IconSet._(this._icons, this.pickers, this.palette);

  final Map<String, ({Color color, List<_Shape> shapes})> _icons;

  /// Icons offered in the forms of a category, a wallet and a goal.
  final Map<String, List<String>> pickers;

  /// Colors offered when the user picks a look, as #RRGGBB.
  final List<String> palette;

  /// The icons of the running app. Set by [load].
  static late IconSet current;

  static const _fallback = 'tag';

  /// Reads the shared icon file.
  static Future<void> load() async {
    final json = jsonDecode(await rootBundle.loadString('packages/simo_shared/icons.json')) as Json;
    current = IconSet._(
      {
        for (final MapEntry(:key, :value) in (json['icons'] as Json).entries)
          key: (
            color: parseColor((value as Json)['color'] as String),
            shapes: listOf(value['shapes'], (shape) => (fill: shape['kind'] == 'fill', tone: shape['tone'] as String, path: shape['d'] as String)),
          ),
      },
      {for (final MapEntry(:key, :value) in (json['pickers'] as Json).entries) key: List<String>.from(value as List)},
      List<String>.from(json['palette'] as List),
    );
  }

  /// Returns an icon. Unknown names fall back to a tag.
  ({Color color, List<_Shape> shapes}) find(String? name) => _icons[name] ?? _icons[_fallback]!;
}

/// Reads a #RRGGBB color.
Color parseColor(String hex) => Color(0xFF000000 | int.parse(hex.substring(1), radix: 16));

/// Mixes a color with white; amount 1 keeps the color.
Color tint(Color color, double amount) => Color.lerp(Colors.white, color, amount)!;

/// Darkens a very light color until it stays readable on its own pale tile.
Color readable(Color color) {
  final background = tint(color, 0.15).computeLuminance() + 0.05;
  var result = color;
  while (background / (result.computeLuminance() + 0.05) < 3) {
    result = Color.lerp(Colors.black, result, 0.94)!;
  }
  return result;
}

const _people = ['#5F6C78', '#0B6F67', '#2469D6', '#7650B8', '#B4552D', '#1F9254', '#B02A9A'];

/// Picks a stable color for a person's initial, the same as on the web.
Color personColor(String name) => parseColor(_people[name.runes.fold(0, (sum, rune) => sum + rune) % _people.length]);

/// Draws a two-tone icon without a tile.
class Glyph extends StatelessWidget {
  /// Creates an icon. Without a [color] it uses its own.
  const Glyph(this.icon, {this.color, this.size = 20, super.key});

  /// Name in the shared icon file.
  final String? icon;

  /// #RRGGBB.
  final String? color;

  /// Width and height.
  final double size;

  @override
  Widget build(BuildContext context) => CustomPaint(size: Size.square(size), painter: _GlyphPainter(icon, _main(icon, color)));
}

Color _main(String? icon, String? color) => readable(color == null ? IconSet.current.find(icon).color : parseColor(color));

class _GlyphPainter extends CustomPainter {
  const _GlyphPainter(this.icon, this.main);

  final String? icon;
  final Color main;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.scale(size.width / 24);
    for (final shape in IconSet.current.find(icon).shapes) {
      final color = switch (shape.tone) {
        'light' => tint(main, 0.45),
        'badge' => tint(main, 0.15),
        _ => main,
      };
      canvas.drawPath(svgPath(shape.path), shape.fill ? (Paint()..color = color) : strokePaint(color, 2.2));
    }
  }

  @override
  bool shouldRepaint(_GlyphPainter old) => old.icon != icon || old.main != main;
}

/// Draws an icon on its pale rounded tile.
class Tile extends StatelessWidget {
  /// Creates a tile of [size] logical pixels.
  const Tile(this.icon, {this.color, this.size = 40, super.key});

  /// Name in the shared icon file.
  final String? icon;

  /// #RRGGBB.
  final String? color;

  /// Width and height.
  final double size;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: BoxDecoration(color: tint(_main(icon, color), 0.15), borderRadius: BorderRadius.circular(size * 0.34)),
    child: Glyph(icon, color: color, size: size * 0.6),
  );
}

/// Shows a person's initial in a circle.
class Initial extends StatelessWidget {
  /// Creates the circle for [name].
  const Initial(this.name, {this.size = 44, super.key});

  /// The person.
  final String name;

  /// Diameter.
  final double size;

  @override
  Widget build(BuildContext context) {
    final color = personColor(name);
    final letter = name.trim().split(RegExp(r'\s+')).last.characters.firstOrNull ?? '?';
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(shape: BoxShape.circle, color: tint(color, 0.17)),
        child: Text(
          letter.toUpperCase(),
          style: TextStyle(color: readable(color), fontSize: size * 0.38, fontWeight: FontWeight.w600),
        ),
      ),
    );
  }
}

/// The Simo mark: a zigzag S that ends in a rising arrow.
class Logo extends StatelessWidget {
  /// Creates the mark. [onBrand] is the version for a teal background.
  const Logo({this.size = 34, this.onBrand = true, super.key});

  /// Width and height.
  final double size;

  /// White circle instead of a teal one.
  final bool onBrand;

  @override
  Widget build(BuildContext context) => Semantics(
    label: 'Simo',
    image: true,
    child: CustomPaint(size: Size.square(size), painter: _LogoPainter(onBrand)),
  );
}

class _LogoPainter extends CustomPainter {
  const _LogoPainter(this.onBrand);

  final bool onBrand;

  @override
  void paint(Canvas canvas, Size size) {
    final gold = onBrand ? Palette.yellow : const Color(0xFFF5A800);
    final face = onBrand ? Colors.white : Palette.brand;
    final mark = onBrand ? Palette.brand : Colors.white;
    final arrow = svgPath('M66.1 33.4L54.8 31.2L59.4 42.8Z');
    canvas
      ..scale(size.width / 77)
      ..translate(-11.5, -11.5)
      ..drawCircle(const Offset(50, 50), 38.5, Paint()..color = gold)
      ..drawCircle(const Offset(50, 50), 33.5, Paint()..color = face)
      ..drawCircle(const Offset(50, 50), 30.2, strokePaint(gold.withValues(alpha: 0.75), 1.8))
      ..drawPath(svgPath('M36.2 66.1L59.2 56.9L37.1 44.9L58.7 36.4'), strokePaint(mark, 7.5))
      ..drawPath(arrow, Paint()..color = mark)
      ..drawPath(arrow, strokePaint(mark, 2.4));
  }

  @override
  bool shouldRepaint(_LogoPainter old) => old.onBrand != onBrand;
}

/// Draws the share of a whole as a ring, with the newest part in yellow.
class Ring extends StatelessWidget {
  /// Creates a ring. [percent] may be above 100.
  const Ring(this.percent, {this.previous, this.size = 58, this.child, super.key});

  /// How much is reached.
  final double percent;

  /// How much was reached before the last step.
  final double? previous;

  /// Diameter.
  final double size;

  /// Replaces the percentage in the middle.
  final Widget? child;

  @override
  Widget build(BuildContext context) => CustomPaint(
    painter: _RingPainter(percent.clamp(0, 100), previous?.clamp(0, 100).toDouble()),
    child: SizedBox.square(
      dimension: size,
      child: Center(
        child:
            child ??
            Text(
              '${percent.clamp(0, 100).floor()}%',
              style: TextStyle(fontSize: size * 0.22, fontWeight: FontWeight.w600),
            ),
      ),
    ),
  );
}

class _RingPainter extends CustomPainter {
  const _RingPainter(this.percent, this.previous);

  final double percent;
  final double? previous;

  @override
  void paint(Canvas canvas, Size size) {
    final width = size.width * 0.085;
    final area = (Offset.zero & size).deflate(width / 2);
    void arc(double part, Color color) => canvas.drawArc(area, -pi / 2, 2 * pi * part / 100, false, strokePaint(color, width));
    arc(100, Palette.track);
    if (percent <= 0) return;
    if (previous != null) arc(percent, Palette.yellow);
    if (previous != 0) arc(min(previous ?? percent, percent), Palette.brand);
  }

  @override
  bool shouldRepaint(_RingPainter old) => old.percent != percent || old.previous != previous;
}
