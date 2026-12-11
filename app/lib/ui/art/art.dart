import 'dart:math';

import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/springs.dart';
import '../widgets/flag.dart';
import '../widgets/v_coin.dart';
import '../widgets/vesmo_logo.dart';

/// Style A ("silver objects") building blocks for onboarding and empty screens.

/// Bobs its child gently up and down forever, with an optional tilt.
/// Still when the phone asks for less motion; stops when off screen.
class Floating extends StatefulWidget {
  const Floating({
    super.key,
    required this.child,
    this.amplitude = 8,
    this.period = const Duration(milliseconds: 4600),
    this.phase = 0,
    this.tilt = 0,
  });
  final Widget child;

  /// How far it rises, in logical pixels.
  final double amplitude;
  final Duration period;

  /// Where in the cycle it starts (0–1), so neighbours don't move in step.
  final double phase;

  /// A resting tilt in degrees; it wobbles 2° around it while floating.
  final double tilt;

  @override
  State<Floating> createState() => _FloatingState();
}

class _FloatingState extends State<Floating> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController(vsync: this, duration: widget.period);

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (reduceMotion(context)) {
      _c.stop();
    } else if (!_c.isAnimating) {
      _c.repeat();
    }
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => RepaintBoundary(
        child: AnimatedBuilder(
          animation: _c,
          child: widget.child,
          builder: (context, child) {
            final wave = (1 - cos(((_c.value + widget.phase) % 1) * 2 * pi)) / 2; // 0 → 1 → 0
            final out = Transform.translate(offset: Offset(0, -widget.amplitude * wave), child: child);
            if (widget.tilt == 0) return out;
            return Transform.rotate(angle: (widget.tilt + 2 * wave) * pi / 180, child: out);
          },
        ),
      );
}

/// A soft round glow behind the art.
class Glow extends StatelessWidget {
  const Glow({super.key, required this.size, this.color = Colors.white, this.opacity = .1});
  final double size;
  final Color color;
  final double opacity;

  @override
  Widget build(BuildContext context) => IgnorePointer(
        child: Container(
          width: size,
          height: size,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            gradient: RadialGradient(colors: [color.withValues(alpha: opacity), color.withValues(alpha: 0)]),
          ),
        ),
      );
}

/// Apps drawn as tiles in the art (marks bundled, so first launch works offline).
enum Brand {
  whatsapp(Color(0xFF25D366), Color(0xFF0F2D1E)),
  telegram(Color(0xFF26A5E4), Color(0xFF0D2533)),
  google(Color(0xFF4285F4), Color(0xFF16213A)),
  tiktok(Color(0xFFF5F5F5), Color(0xFF242424));

  const Brand(this.mark, this.tile);
  final Color mark, tile;
}

const _shadow = BoxShadow(color: Color(0xF2000000), blurRadius: 30, offset: Offset(0, 14), spreadRadius: -10);

class BrandTile extends StatelessWidget {
  const BrandTile(this.brand, {super.key, this.size = 56});
  final Brand brand;
  final double size;

  @override
  Widget build(BuildContext context) => Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: brand.tile,
          borderRadius: BorderRadius.circular(size * .3),
          border: Border.all(color: const Color(0x0FFFFFFF)),
          boxShadow: const [_shadow],
        ),
        child: SvgPicture.asset(
          'assets/brands/${brand.name}.svg',
          width: size * .5,
          height: size * .5,
          colorFilter: ColorFilter.mode(brand.mark, BlendMode.srcIn),
        ),
      );
}

/// The Vesmo SIM-card mark as a big silver object, with a shadow under it.
class SilverMark extends StatelessWidget {
  const SilverMark({super.key, this.size = 186});
  final double size;

  @override
  Widget build(BuildContext context) => SizedBox(
        width: size,
        height: size,
        child: Stack(clipBehavior: Clip.none, children: [
          // The card fills 78 % of the mark's width; its shadow sits below it.
          Positioned(
            left: size * .2,
            right: size * .2,
            top: size * .25,
            bottom: size * .05,
            child: DecoratedBox(
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(size * .14),
                boxShadow: [BoxShadow(color: const Color(0xB3000000), blurRadius: size * .24, offset: Offset(0, size * .12))],
              ),
            ),
          ),
          SvgPicture.string(vesmoMarkSvg, width: size, height: size),
        ]),
      );
}

/// A silver V coin for the art: VCoin's look, but decorative (no label).
class ArtCoin extends StatelessWidget {
  const ArtCoin({super.key, required this.size});
  final double size;

  @override
  Widget build(BuildContext context) => VCoin.face(size);
}

/// A country flag as a coin with a dark rim.
class FlagCoin extends StatelessWidget {
  const FlagCoin(this.iso, {super.key, this.size = 62});
  final String iso;
  final double size;

  @override
  Widget build(BuildContext context) => Container(
        width: size,
        height: size,
        padding: const EdgeInsets.all(3),
        decoration: const BoxDecoration(
          shape: BoxShape.circle,
          color: Color(0xFF1A1A1A),
          boxShadow: [BoxShadow(color: Color(0xFF4A4A4A), spreadRadius: 1.5), _shadow],
        ),
        child: Flag(iso, size: size - 6),
      );
}
