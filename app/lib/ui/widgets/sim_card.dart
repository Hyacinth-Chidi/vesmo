import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../format.dart';
import '../../names.dart';
import '../theme.dart';

/// The number as a brushed-silver SIM card (direction A in the owner's dark style).
class SimCard extends StatelessWidget {
  const SimCard({
    super.key,
    required this.phone,
    required this.subtitle,
    required this.left,
    this.onCopy,
    this.bump,
  });
  final String phone;
  final String subtitle;
  final Duration? left;
  final VoidCallback? onCopy;

  /// Scales the card by 1 + 0.08 × value: a spring kick makes it bump.
  final Animation<double>? bump;

  @override
  Widget build(BuildContext context) {
    final b = bump;
    final card = _card();
    if (b == null) return card;
    return AnimatedBuilder(
      animation: b,
      child: card,
      builder: (context, child) => Transform.scale(scale: 1 + .08 * b.value, child: child),
    );
  }

  Widget _card() {
    return AspectRatio(
      aspectRatio: 1.62,
      child: ClipPath(
        clipper: _SimClip(),
        child: Container(
          padding: const EdgeInsets.all(18),
          decoration: const BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topLeft,
              end: Alignment.bottomRight,
              colors: VesmoColors.simSilver,
              stops: [0, .38, .66, 1],
            ),
          ),
          child: Stack(
            children: [
              Positioned(
                left: 0,
                top: 0,
                child: Text(
                  'vesmo',
                  style: ui(14, weight: 700, color: VesmoColors.simInk),
                ),
              ),
              Positioned(left: 0, top: 44, child: _Chip()),
              if (left != null)
                Positioned(
                  right: 0,
                  top: 38,
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: [
                      Text(
                        'Time left',
                        style: ui(11, color: const Color(0xFF4A4A4A)),
                      ),
                      Text(
                        formatCountdown(left!),
                        style: numberStyle(21, color: VesmoColors.simInk),
                      ),
                    ],
                  ),
                ),
              Positioned(
                left: 0,
                right: 0,
                bottom: 22,
                child: Row(
                  children: [
                    Expanded(
                      child: FittedBox(
                        fit: BoxFit.scaleDown,
                        alignment: Alignment.centerLeft,
                        child: Text(
                          formatPhone(phone),
                          style: numberStyle(22, color: VesmoColors.simInk),
                        ),
                      ),
                    ),
                    if (onCopy != null)
                      Pressable(scale: .85, child: IconButton(
                        tooltip: 'Copy number',
                        onPressed: onCopy,
                        icon: const Icon(
                          Icons.copy_rounded,
                          size: 19,
                          color: VesmoColors.simInk,
                        ),
                      )),
                  ],
                ),
              ),
              Positioned(
                left: 0,
                bottom: 0,
                child: Text(
                  subtitle,
                  style: ui(12, color: const Color(0xFF4A4A4A)),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Chip extends StatelessWidget {
  @override
  Widget build(BuildContext context) => Container(
    width: 46,
    height: 36,
    decoration: BoxDecoration(
      borderRadius: BorderRadius.circular(7),
      gradient: const LinearGradient(
        colors: [Color(0xFFD8D8D8), Color(0xFFA9A9A9)],
      ),
      border: Border.all(color: const Color(0xFF9A9A9A)),
    ),
    child: Center(
      child: Container(
        width: 18,
        height: 22,
        decoration: BoxDecoration(
          borderRadius: BorderRadius.circular(3),
          border: Border.all(color: const Color(0xFF8F8F8F)),
        ),
      ),
    ),
  );
}

/// A card with the top-right corner cut off, like a SIM.
class _SimClip extends CustomClipper<Path> {
  @override
  Path getClip(Size s) {
    const r = 16.0;
    final cut = s.width * 0.14;
    return Path()
      ..moveTo(r, 0)
      ..lineTo(s.width - cut, 0)
      ..lineTo(s.width, cut)
      ..lineTo(s.width, s.height - r)
      ..quadraticBezierTo(s.width, s.height, s.width - r, s.height)
      ..lineTo(r, s.height)
      ..quadraticBezierTo(0, s.height, 0, s.height - r)
      ..lineTo(0, r)
      ..quadraticBezierTo(0, 0, r, 0)
      ..close();
  }

  @override
  bool shouldReclip(covariant CustomClipper<Path> oldClipper) => false;
}
