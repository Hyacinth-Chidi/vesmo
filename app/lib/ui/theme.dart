import 'package:material_ui/material_ui.dart';

import 'motion/page_transitions.dart';

/// The owner's dark reference style (2026-12-10).
abstract final class VesmoColors {
  static const background = Color(0xFF000000);
  static const panel = Color(0xFF161616);
  static const raised = Color(0xFF1F1F1F);
  static const line = Color(0xFF2A2A2A);
  static const text = Color(0xFFF5F5F5);
  static const muted = Color(0xFF8A8A8A);
  static const faint = Color(0xFF5C5C5C);
  static const success = Color(0xFF3DD68C);
  static const danger = Color(0xFFE5484D);
  static const warning = Color(0xFFF5A524);
  static const simInk = Color(0xFF141414);
  static const simSilver = [Color(0xFFCFCFCF), Color(0xFFF4F4F4), Color(0xFFBDBDBD), Color(0xFFE8E8E8)];
}

const _ui = 'HankenGrotesk';
const _num = 'Archivo';

/// Hanken Grotesk at a weight (the font is variable, so the weight axis is set too).
TextStyle ui(double size, {int weight = 400, Color color = VesmoColors.text, double? height}) => TextStyle(
      fontFamily: _ui,
      fontSize: size,
      height: height,
      color: color,
      fontWeight: FontWeight.values[(weight ~/ 100) - 1],
      fontVariations: [FontVariation('wght', weight.toDouble())],
    );

/// Archivo, wide, tabular figures — phone numbers and codes.
TextStyle numberStyle(double size, {int weight = 700, Color color = VesmoColors.text, double letterSpacing = 0.4}) => TextStyle(
      fontFamily: _num,
      fontSize: size,
      color: color,
      letterSpacing: letterSpacing,
      fontWeight: FontWeight.values[(weight ~/ 100) - 1],
      fontVariations: [FontVariation('wght', weight.toDouble()), const FontVariation('wdth', 115)],
      fontFeatures: const [FontFeature.tabularFigures()],
    );

TextStyle codeStyle({double size = 40, Color color = VesmoColors.text}) =>
    numberStyle(size, weight: 750, color: color, letterSpacing: 3);

ThemeData vesmoTheme() {
  final scheme = const ColorScheme.dark(
    surface: VesmoColors.background,
    primary: Colors.white,
    onPrimary: Colors.black,
    secondary: VesmoColors.raised,
    onSecondary: VesmoColors.text,
    error: VesmoColors.danger,
    onSurface: VesmoColors.text,
    outline: VesmoColors.line,
  );
  return ThemeData(
    useMaterial3: true,
    colorScheme: scheme,
    scaffoldBackgroundColor: VesmoColors.background,
    fontFamily: _ui,
    // No Android ripples: things sink under the finger instead (Pressable).
    splashFactory: NoSplash.splashFactory,
    highlightColor: Colors.transparent,
    hoverColor: Colors.transparent,
    pageTransitionsTheme: const PageTransitionsTheme(builders: {
      TargetPlatform.android: VesmoPageTransitionsBuilder(),
      TargetPlatform.iOS: VesmoPageTransitionsBuilder(),
    }),
    textTheme: TextTheme(
      headlineMedium: ui(26, weight: 500),
      titleLarge: ui(20, weight: 500),
      titleMedium: ui(16, weight: 600),
      bodyLarge: ui(15),
      bodyMedium: ui(14),
      bodySmall: ui(12, color: VesmoColors.muted),
      labelLarge: ui(14, weight: 600),
    ),
    appBarTheme: AppBarTheme(
      backgroundColor: VesmoColors.background,
      foregroundColor: VesmoColors.text,
      elevation: 0,
      titleTextStyle: ui(20, weight: 500),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        backgroundColor: Colors.white,
        foregroundColor: Colors.black,
        disabledBackgroundColor: VesmoColors.line,
        minimumSize: const Size.fromHeight(48),
        shape: const StadiumBorder(),
        textStyle: ui(15, weight: 600),
      ),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: VesmoColors.text,
        backgroundColor: VesmoColors.panel,
        side: const BorderSide(color: VesmoColors.line),
        minimumSize: const Size.fromHeight(48),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
        textStyle: ui(14, weight: 500),
      ),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(foregroundColor: VesmoColors.text, textStyle: ui(14, weight: 500)),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: VesmoColors.panel,
      hintStyle: ui(14, color: const Color(0xFF6E6E6E)),
      labelStyle: ui(14, color: VesmoColors.muted),
      contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      border: OutlineInputBorder(borderRadius: BorderRadius.circular(14), borderSide: const BorderSide(color: VesmoColors.line)),
      enabledBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(14), borderSide: const BorderSide(color: VesmoColors.line)),
      focusedBorder: OutlineInputBorder(borderRadius: BorderRadius.circular(14), borderSide: const BorderSide(color: VesmoColors.muted)),
    ),
    dividerColor: const Color(0xFF232323),
    snackBarTheme: SnackBarThemeData(
      backgroundColor: VesmoColors.raised,
      contentTextStyle: ui(14),
      behavior: SnackBarBehavior.floating,
    ),
    dialogTheme: DialogThemeData(backgroundColor: VesmoColors.panel, titleTextStyle: ui(18, weight: 600), contentTextStyle: ui(14, color: VesmoColors.muted)),
    bottomSheetTheme: const BottomSheetThemeData(backgroundColor: VesmoColors.panel, showDragHandle: true),
  );
}
