import 'package:material_ui/material_ui.dart';

import '../theme.dart';

/// The vCredits mark: a small brushed-silver coin with a wide V, the same
/// finish as the SIM card.
class VCoin extends StatelessWidget {
  const VCoin({super.key, this.size = 16});
  final double size;

  @override
  Widget build(BuildContext context) => Semantics(label: 'vCredits', excludeSemantics: true, child: face(size));

  /// The coin's look alone, for decorative art (no "vCredits" label).
  static Widget face(double size) => Container(
          width: size,
          height: size,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            gradient: const LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: VesmoColors.simSilver,
              stops: [0, .38, .66, 1],
            ),
            border: Border.all(color: const Color(0xFF9A9A9A), width: size >= 24 ? 1 : .7),
          ),
          child: Text('V', style: numberStyle(size * .58, color: VesmoColors.simInk, weight: 800, letterSpacing: 0).copyWith(height: 1)),
        );
}

/// A price or balance: coin, then the grouped number.
class VAmount extends StatelessWidget {
  const VAmount(this.text, {super.key, this.style, this.coin = 16, this.gap = 5});
  final String text;
  final TextStyle? style;
  final double coin, gap;

  @override
  Widget build(BuildContext context) => Row(mainAxisSize: MainAxisSize.min, children: [
        VCoin(size: coin),
        SizedBox(width: gap),
        Text(text, style: style),
      ]);
}
