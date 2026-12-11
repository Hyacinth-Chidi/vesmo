import 'package:flutter/physics.dart';
import 'package:material_ui/material_ui.dart';

import '../theme.dart';
import 'springs.dart';

/// Opens a Vesmo sheet: it rises on a spring while the whole app behind it
/// (tab bar included) shrinks back; drag it down to close it.
Future<T?> showVesmoSheet<T>(BuildContext context, {required WidgetBuilder builder, bool dismissible = true}) =>
    Navigator.of(context, rootNavigator: true).push(VesmoSheetRoute<T>(builder: builder, dismissible: dismissible));

/// Closing never bounces.
final _closeSpring = SpringDescription.withDurationAndBounce(duration: const Duration(milliseconds: 380));

class VesmoSheetRoute<T> extends PopupRoute<T> {
  VesmoSheetRoute({required this.builder, this.dismissible = true});
  final WidgetBuilder builder;
  final bool dismissible;

  /// Speed of the finger when a drag closed the sheet, in sheet heights / s.
  double _closeVelocity = 0;

  @override
  Color? get barrierColor => Colors.black.withValues(alpha: .6);

  @override
  bool get barrierDismissible => dismissible;

  @override
  String? get barrierLabel => 'Close';

  @override
  Duration get transitionDuration => const Duration(milliseconds: 460);

  @override
  Duration get reverseTransitionDuration => const Duration(milliseconds: 380);

  bool get _still => navigator != null && reduceMotion(navigator!.context);

  @override
  Simulation? createSimulation({required bool forward}) {
    if (_still) return null;
    final from = controller!.value;
    return forward
        ? SpringSimulation(VesmoSprings.sheet, from, 1, 0, snapToEnd: true)
        : SpringSimulation(_closeSpring, from, 0, _closeVelocity, snapToEnd: true);
  }

  @override
  DelegatedTransitionBuilder? get delegatedTransition => _shrinkBehind;

  @override
  Widget buildPage(BuildContext context, Animation<double> animation, Animation<double> secondaryAnimation) {
    final keyboard = MediaQuery.viewInsetsOf(context).bottom;
    return Align(
      alignment: Alignment.bottomCenter,
      child: Padding(
        padding: EdgeInsets.only(bottom: keyboard),
        // The sheet already sits above the keyboard; its content must not pad again.
        child: MediaQuery.removeViewInsets(context: context, removeBottom: true, child: _SheetSurface(route: this)),
      ),
    );
  }

  @override
  Widget buildTransitions(BuildContext context, Animation<double> animation, Animation<double> secondaryAnimation, Widget child) =>
      reduceMotion(context) ? FadeTransition(opacity: animation, child: child) : child;

  double get _value => controller!.value;

  void _dragTo(double value) => controller!.value = value.clamp(0.0, 1.0);

  void _release(double velocity) {
    final value = controller!.value;
    if (velocity < -1.4 || (value < .7 && velocity < .4)) {
      _closeVelocity = velocity;
      if (isCurrent) navigator!.pop();
    } else {
      controller!.animateWith(SpringSimulation(VesmoSprings.sheet, value, 1, velocity, snapToEnd: true));
    }
  }
}

/// The screen behind a sheet: shrinks to 92.5 %, drops 40 px, rounds its
/// corners and gains a faint outline as the sheet comes up.
Widget? _shrinkBehind(BuildContext context, Animation<double> animation, Animation<double> secondaryAnimation,
    bool allowSnapshotting, Widget? child) {
  if (reduceMotion(context)) return child;
  return AnimatedBuilder(
    animation: secondaryAnimation,
    child: child,
    builder: (context, child) {
      final t = secondaryAnimation.value.clamp(0.0, 1.0);
      final s = 1 - .075 * t;
      final radius = BorderRadius.circular(26 * t);
      return Transform(
        key: const ValueKey('sheet-behind'),
        alignment: Alignment.topCenter,
        transform: Matrix4.translationValues(0, 40 * t, 0)..multiply(Matrix4.diagonal3Values(s, s, 1)),
        child: ClipRRect(
          borderRadius: radius,
          child: DecoratedBox(
            position: DecorationPosition.foreground,
            decoration: BoxDecoration(
              borderRadius: radius,
              border: Border.all(color: Colors.white.withValues(alpha: .1 * t)),
            ),
            child: child,
          ),
        ),
      );
    },
  );
}

class _SheetSurface extends StatefulWidget {
  const _SheetSurface({required this.route});
  final VesmoSheetRoute<dynamic> route;
  @override
  State<_SheetSurface> createState() => _SheetSurfaceState();
}

class _SheetSurfaceState extends State<_SheetSurface> with SingleTickerProviderStateMixin {
  /// How far the sheet has been pulled up past fully open, in sheet heights.
  late final AnimationController _over = AnimationController.unbounded(vsync: this);
  final _key = GlobalKey();

  @override
  void dispose() {
    _over.dispose();
    super.dispose();
  }

  double get _height => (_key.currentContext?.size?.height ?? 1).clamp(1.0, double.infinity);

  void _update(DragUpdateDetails d) {
    final route = widget.route;
    final delta = d.primaryDelta! / _height;
    final value = route._value;
    if (delta < 0 && value >= 1) {
      _over.value -= delta;
    } else if (delta > 0 && _over.value > 0) {
      _over.value = (_over.value - delta).clamp(0.0, double.infinity);
    } else {
      route._dragTo(value - delta);
    }
  }

  void _end(DragEndDetails d) {
    if (_over.value > 0) _over.springTo(0, VesmoSprings.release);
    widget.route._release(-(d.primaryVelocity ?? 0) / _height);
  }

  @override
  Widget build(BuildContext context) {
    final route = widget.route;
    final maxHeight = MediaQuery.sizeOf(context).height - MediaQuery.paddingOf(context).top - 24;
    final still = reduceMotion(context);
    final surface = GestureDetector(
      key: _key,
      behavior: HitTestBehavior.opaque,
      onVerticalDragUpdate: _update,
      onVerticalDragEnd: _end,
      child: ConstrainedBox(
        constraints: BoxConstraints(maxHeight: maxHeight),
        child: Material(
          color: VesmoColors.panel,
          clipBehavior: Clip.antiAlias,
          shape: const RoundedRectangleBorder(borderRadius: BorderRadius.vertical(top: Radius.circular(28))),
          child: SafeArea(
            top: false,
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              Container(
                width: 38,
                height: 5,
                margin: const EdgeInsets.only(top: 10, bottom: 18),
                decoration: BoxDecoration(color: const Color(0xFF4A4A4A), borderRadius: BorderRadius.circular(3)),
              ),
              Flexible(child: Builder(builder: route.builder)),
            ]),
          ),
        ),
      ),
    );
    if (still) return surface;
    return AnimatedBuilder(
      animation: Listenable.merge([route.animation, _over]),
      child: surface,
      builder: (context, child) {
        final rise = 1 - route.animation!.value;
        final pull = _over.value <= 0 ? 0.0 : .12 * (1 - 1 / (1 + _over.value * 4));
        return FractionalTranslation(translation: Offset(0, rise - pull), child: child);
      },
    );
  }
}
