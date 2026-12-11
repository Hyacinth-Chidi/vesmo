import 'package:cupertino_ui/cupertino_ui.dart' show CupertinoPageTransitionsBuilder;
import 'package:material_ui/material_ui.dart';

import 'springs.dart';

/// The iPhone push: the new screen slides in from the right while the one
/// behind slips back a third and dims; dragging from the left edge goes back.
/// With "Remove animations" on, screens simply fade.
class VesmoPageTransitionsBuilder extends PageTransitionsBuilder {
  const VesmoPageTransitionsBuilder();

  static const _cupertino = CupertinoPageTransitionsBuilder();

  /// How dark the screen behind gets when a new one covers it.
  static const dim = .45;

  @override
  Duration get transitionDuration => _cupertino.transitionDuration;

  @override
  Widget buildTransitions<T>(
    PageRoute<T> route,
    BuildContext context,
    Animation<double> animation,
    Animation<double> secondaryAnimation,
    Widget child,
  ) {
    if (reduceMotion(context)) return FadeTransition(opacity: animation, child: child);
    return Stack(fit: StackFit.passthrough, children: [
      _cupertino.buildTransitions(route, context, animation, secondaryAnimation, child),
      Positioned.fill(
        child: IgnorePointer(
          child: FadeTransition(
            key: const ValueKey('page-dim'),
            opacity: secondaryAnimation.drive(Tween(begin: 0.0, end: dim)),
            child: const ColoredBox(color: Colors.black),
          ),
        ),
      ),
    ]);
  }
}
