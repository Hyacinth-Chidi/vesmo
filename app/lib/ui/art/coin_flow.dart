import 'dart:math';
import 'dart:ui' show PathMetric;

import 'package:material_ui/material_ui.dart';

import '../motion/springs.dart';
import '../theme.dart';
import 'art.dart';

/// V coins fly along a dotted arc into one big V coin (the balance coin);
/// each arrival gives a soft pulse and a green ring (owner's option B).
/// Laid out in a 264 × 330 box; scale it with a FittedBox where needed.
class CoinFlowArt extends StatefulWidget {
  const CoinFlowArt({super.key, this.pill});

  /// Optional label under the big coin, e.g. "+V 302 back".
  final Widget? pill;

  static const size = Size(264, 330);

  @override
  State<CoinFlowArt> createState() => _CoinFlowArtState();
}

/// Time in seconds, forever.
class _Clock extends Simulation {
  @override
  double x(double time) => time;
  @override
  double dx(double time) => 1;
  @override
  bool isDone(double time) => false;
}

class _CoinFlowArtState extends State<CoinFlowArt> with SingleTickerProviderStateMixin {
  static const _cycle = 3.3, _gap = 1.1, _coins = 3;
  static const _p0 = Offset(230, 22), _p1 = Offset(248, 112), _p2 = Offset(196, 168), _p3 = Offset(132, 214);
  static const _ease = Cubic(.55, 0, .8, .6);
  static const _bigLeft = 74.0, _bigTop = 156.0, _big = 116.0, _coin = 42.0;

  late final AnimationController _t = AnimationController.unbounded(vsync: this);
  bool _still = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _still = reduceMotion(context);
    if (_still) {
      _t.stop();
    } else if (!_t.isAnimating) {
      _t.animateWith(_Clock());
    }
  }

  @override
  void dispose() {
    _t.dispose();
    super.dispose();
  }

  static Offset _bezier(double t) {
    final u = 1 - t;
    return _p0 * (u * u * u) + _p1 * (3 * u * u * t) + _p2 * (3 * u * t * t) + _p3 * (t * t * t);
  }

  @override
  Widget build(BuildContext context) {
    final glow = Positioned(left: _p3.dx - 130, top: _p3.dy - 130, child: const Glow(size: 260, color: VesmoColors.success, opacity: .2));
    final pill = widget.pill == null ? null : Positioned(left: 0, right: 0, top: 292, child: Center(child: widget.pill));
    if (_still) {
      return SizedBox.fromSize(
        size: CoinFlowArt.size,
        child: Stack(clipBehavior: Clip.none, children: [
          glow,
          const Positioned(left: _bigLeft, top: _bigTop, child: ArtCoin(size: _big)),
          ?pill,
        ]),
      );
    }
    return RepaintBoundary(
      child: SizedBox.fromSize(
        size: CoinFlowArt.size,
        child: AnimatedBuilder(
          animation: _t,
          builder: (context, _) {
            final time = _t.value;
            // Each arrival (every 1.1 s once the first coin lands) pulses the big coin and sends out a ring.
            var pulse = 1.0, ringScale = 1.0, ringOpacity = 0.0;
            if (time >= _cycle) {
              final w = ((time - _cycle) % _gap) / _gap;
              if (w < .35) pulse = 1.08 - .08 * Curves.easeOut.transform(w / .35);
              ringScale = 1 + .75 * w;
              ringOpacity = .7 * (1 - w);
            }
            return Stack(clipBehavior: Clip.none, children: [
              glow,
              const Positioned.fill(child: CustomPaint(painter: _DottedArc())),
              Positioned(
                left: _bigLeft,
                top: _bigTop,
                child: Transform.scale(
                  scale: ringScale,
                  child: Container(
                    width: _big,
                    height: _big,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      border: Border.all(color: VesmoColors.success.withValues(alpha: ringOpacity), width: 2),
                    ),
                  ),
                ),
              ),
              Positioned(left: _bigLeft, top: _bigTop, child: Transform.scale(scale: pulse, child: const ArtCoin(size: _big))),
              for (var k = 0; k < _coins; k++) ?_flyingCoin(time - k * _gap),
              ?pill,
            ]);
          },
        ),
      ),
    );
  }

  /// One coin [since] seconds after its first launch (null before it).
  Widget? _flyingCoin(double since) {
    if (since < 0) return null;
    final u = (since % _cycle) / _cycle;
    final at = _bezier(_ease.transform(u));
    final scale = u < .88 ? 1 - .1 * (u / .88) : .9 - .45 * ((u - .88) / .12);
    final opacity = u < .08 ? u / .08 : (u > .88 ? 1 - (u - .88) / .12 : 1.0);
    return Positioned(
      left: at.dx - _coin / 2,
      top: at.dy - _coin / 2,
      child: Opacity(
        opacity: opacity.clamp(0.0, 1.0),
        child: Transform.scale(scale: max(scale, 0), child: const ArtCoin(size: _coin)),
      ),
    );
  }
}

class _DottedArc extends CustomPainter {
  const _DottedArc();

  @override
  void paint(Canvas canvas, Size size) {
    final path = Path()
      ..moveTo(230, 22)
      ..cubicTo(248, 112, 196, 168, 132, 214);
    final paint = Paint()
      ..color = const Color(0xFF3A3A3A)
      ..strokeWidth = 1.5
      ..style = PaintingStyle.stroke
      ..strokeCap = StrokeCap.round;
    for (final PathMetric m in path.computeMetrics()) {
      for (var d = 0.0; d < m.length; d += 10) {
        canvas.drawPath(m.extractPath(d, min(d + 3, m.length)), paint);
      }
    }
  }

  @override
  bool shouldRepaint(_DottedArc old) => false;
}
