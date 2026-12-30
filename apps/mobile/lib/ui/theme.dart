import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'line_icon.dart';
import 'svg_path.dart';

/// Colors of the interface.
abstract final class Palette {
  static const brand = Color(0xFF0B6F67);
  static const deep = Color(0xFF07524C);
  static const ink = Color(0xFF16211F);
  static const muted = Color(0xFF5B6765);
  static const card = Color(0xFFF3F6F6);
  static const soft = Color(0xFFDDEBE9);
  static const line = Color(0xFFE3E9E8);
  static const track = Color(0xFFCADEDB);
  static const warn = Color(0xFFA83A0C);
  static const over = Color(0xFFD0430F);
  static const expense = Color(0xFFD9363E);
  static const income = Color(0xFF188838);
  static const refund = Color(0xFF2563EB);

  /// Money colors that stay readable on a tinted background.
  static const lossInk = Color(0xFFC2262F);
  static const gainInk = Color(0xFF0E772C);

  /// Backgrounds of the year and month titles between transactions.
  static const year = Color(0xFFDAEAE7);
  static const month = Color(0xFFEDF5F4);

  /// Months that are not selected.
  static const bar = Color(0xFFA6CBC6);

  /// The use of a limit: background, normal and close.
  static const rail = Color(0xFFD5E1DF);
  static const limit = Color(0xFF4F9A92);
  static const near = Color(0xFFE8A90C);

  /// A limit that is passed, on the teal header, where the usual red disappears.
  static const overOnBrand = Color(0xFFFF6B6B);
  static const nearInk = Color(0xFF8A6100);
  static const other = Color(0xFF8A9795);
  static const dangerSoft = Color(0xFFFBEAE3);
  static const error = Color(0xFFC4281C);
  static const mint = Color(0xFF8FE0D6);
  static const yellow = Color(0xFFFFC94D);
  static const switchOff = Color(0xFF8C9A98);
}

/// Color of an amount that counts for or against the user; zero has none.
Color? signColor(double amount) => amount > 0 ? Palette.income : (amount < 0 ? Palette.expense : null);

/// Text styles that repeat across screens.
abstract final class Styles {
  static const hero = TextStyle(fontSize: 28, fontWeight: FontWeight.w600, height: 1.2, letterSpacing: -0.5);
  static const title = TextStyle(fontSize: 18, fontWeight: FontWeight.w600, letterSpacing: 0);
  static const heading = TextStyle(fontSize: 15, fontWeight: FontWeight.w600, letterSpacing: 0);
  static const section = TextStyle(fontSize: 14, fontWeight: FontWeight.w600, letterSpacing: 0);
  static const body = TextStyle(fontSize: 14, fontWeight: FontWeight.w500, letterSpacing: 0);
  static const strong = TextStyle(fontSize: 14, fontWeight: FontWeight.w600, letterSpacing: 0);
  static const label = TextStyle(fontSize: 13.5, color: Palette.muted, letterSpacing: 0);

  /// Shrinks an amount by its digits, so that it leaves room for the words next to it: full
  /// size up to 7 digits, a little smaller up to 9, and smallest from 10.
  static TextStyle amount(String text, TextStyle base) {
    final digits = RegExp(r'\d').allMatches(text).length;
    return base.copyWith(fontSize: base.fontSize! * (digits <= 7 ? 1 : (digits <= 9 ? 0.93 : 0.86)));
  }

  static const small = TextStyle(fontSize: 12.5, color: Palette.muted, letterSpacing: 0);
}

/// Font shared with the web app.
const fontFamily = 'packages/simo_shared/BeVietnamPro';

/// Removes the wide letters of Material, which do not suit this font.
TextTheme _withoutSpacing(TextTheme theme) => theme.copyWith(
  bodyLarge: theme.bodyLarge?.copyWith(letterSpacing: 0),
  bodyMedium: theme.bodyMedium?.copyWith(letterSpacing: 0),
  bodySmall: theme.bodySmall?.copyWith(letterSpacing: 0),
  labelLarge: theme.labelLarge?.copyWith(letterSpacing: 0),
  labelMedium: theme.labelMedium?.copyWith(letterSpacing: 0),
  labelSmall: theme.labelSmall?.copyWith(letterSpacing: 0),
);

/// Builds the only theme of this version: light.
ThemeData buildTheme() {
  final scheme = ColorScheme.fromSeed(
    seedColor: Palette.brand,
    primary: Palette.brand,
    onPrimary: Colors.white,
    surface: Colors.white,
    onSurface: Palette.ink,
    error: Palette.error,
  );
  return ThemeData(
    colorScheme: scheme,
    fontFamily: fontFamily,
    scaffoldBackgroundColor: Colors.white,
    splashFactory: InkSparkle.splashFactory,
    textTheme: _withoutSpacing(ThemeData.light().textTheme.apply(fontFamily: fontFamily, bodyColor: Palette.ink, displayColor: Palette.ink)),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        textStyle: const TextStyle(fontFamily: fontFamily, fontSize: 14, fontWeight: FontWeight.w600, letterSpacing: 0),
      ),
    ),
    bottomSheetTheme: const BottomSheetThemeData(
      backgroundColor: Colors.white,
      surfaceTintColor: Colors.transparent,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(32))),
    ),
    datePickerTheme: const DatePickerThemeData(backgroundColor: Colors.white, surfaceTintColor: Colors.transparent),
    dialogTheme: const DialogThemeData(backgroundColor: Colors.white, surfaceTintColor: Colors.transparent),
  );
}

/// White status bar icons over the teal header.
const lightStatusBar = SystemUiOverlayStyle(
  statusBarColor: Colors.transparent,
  statusBarIconBrightness: Brightness.light,
  statusBarBrightness: Brightness.dark,
  systemNavigationBarColor: Colors.white,
  systemNavigationBarIconBrightness: Brightness.dark,
);

/// Draws a [LineIcon].
class Line extends StatelessWidget {
  /// Creates an icon of [size] logical pixels.
  const Line(this.icon, {this.size = 22, this.color = Palette.ink, this.width = 2, super.key});

  /// The shape.
  final LineIcon icon;

  /// Width and height.
  final double size;

  /// Stroke color.
  final Color color;

  /// Stroke width on the 24x24 grid.
  final double width;

  @override
  Widget build(BuildContext context) => CustomPaint(size: Size.square(size), painter: _LinePainter(icon, color, width));
}

class _LinePainter extends CustomPainter {
  const _LinePainter(this.icon, this.color, this.width);

  final LineIcon icon;
  final Color color;
  final double width;

  @override
  void paint(Canvas canvas, Size size) {
    canvas
      ..scale(size.width / 24)
      ..drawPath(svgPath(icon.path), strokePaint(color, width));
  }

  @override
  bool shouldRepaint(_LinePainter old) => old.icon != icon || old.color != color || old.width != width;
}

/// Creates a paint with round ends and corners.
Paint strokePaint(Color color, double width) => Paint()
  ..color = color
  ..style = PaintingStyle.stroke
  ..strokeWidth = width
  ..strokeCap = StrokeCap.round
  ..strokeJoin = StrokeJoin.round;
