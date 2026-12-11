import 'package:flutter/physics.dart';
import 'package:material_ui/material_ui.dart';

/// The app's springs (spec: onboarding and motion design). iOS-style:
/// a duration and a bounce, not a fixed curve.
abstract final class VesmoSprings {
  static final sheet = _s(460, .16);
  static final press = _s(140, 0);
  static final release = _s(340, .38);
  static final pager = _s(500, .1);
  static final tab = _s(420, .3);
  static final fade = _s(240, 0);
  static final enter = _s(500, .18);
  static final pop = _s(460, .4);
  static final digit = _s(500, .24);
  static final bump = _s(400, .58);

  static SpringDescription _s(int ms, double bounce) =>
      SpringDescription.withDurationAndBounce(duration: Duration(milliseconds: ms), bounce: bounce);
}

final _settle = <SpringDescription, Duration>{};

/// How long a 0→1 run of [s] takes to look at rest: within 0.2 % of the end
/// and slower than 0.02/s, i.e. well under a pixel of movement.
Duration settleTime(SpringDescription s) => _settle.putIfAbsent(s, () {
      final sim = SpringSimulation(s, 0, 1, 0);
      for (var ms = 1; ms <= 3000; ms++) {
        final t = ms / 1000;
        if ((sim.x(t) - 1).abs() < .002 && sim.dx(t).abs() < .02) return Duration(milliseconds: ms);
      }
      return const Duration(seconds: 3);
    });

/// A spring as a curve over its own settle time, overshoot included — for
/// places that need a fixed-duration animation (page jumps, staggered items).
class SpringCurve extends Curve {
  SpringCurve(this.spring) : _sim = SpringSimulation(spring, 0, 1, 0), _secs = settleTime(spring).inMicroseconds / 1e6;
  final SpringDescription spring;
  final SpringSimulation _sim;
  final double _secs;

  @override
  double transformInternal(double t) => _sim.x(t * _secs);
}

/// True when the phone asks for less motion ("Remove animations").
bool reduceMotion(BuildContext context) => MediaQuery.maybeDisableAnimationsOf(context) ?? false;

extension SpringDrive on AnimationController {
  /// Moves on a spring from the current value to [target], keeping [velocity].
  TickerFuture springTo(double target, SpringDescription s, {double velocity = 0}) =>
      animateWith(SpringSimulation(s, value, target, velocity, snapToEnd: true));
}
