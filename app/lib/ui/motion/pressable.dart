import 'package:flutter/gestures.dart' show kTouchSlop;
import 'package:material_ui/material_ui.dart';

import 'springs.dart';

/// Sinks under the finger and springs back on release, instead of a ripple.
/// Only listens to pointers, so the wrapped button or InkWell keeps its own
/// taps and semantics. Moving the finger (a scroll) cancels the press.
class Pressable extends StatefulWidget {
  const Pressable({super.key, required this.child, this.scale = .96, this.highlight = false, this.enabled = true});
  final Widget child;
  final double scale;

  /// Rows also get a faint white highlight while pressed.
  final bool highlight;
  final bool enabled;

  @override
  State<Pressable> createState() => _PressableState();
}

class _PressableState extends State<Pressable> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController.unbounded(vsync: this);
  int? _pointer;
  Offset _down = Offset.zero;

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  void _to(double v, SpringDescription s) {
    if (reduceMotion(context)) {
      _c.value = v;
    } else {
      _c.springTo(v, s);
    }
  }

  /// A disabled button or row doesn't sink, so it never looks tappable.
  bool get _active {
    final c = widget.child;
    if (!widget.enabled) return false;
    if (c is ButtonStyleButton) return c.enabled;
    if (c is IconButton) return c.onPressed != null;
    if (c is InkWell) return c.onTap != null;
    if (c is ListTile) return c.enabled && c.onTap != null;
    return true;
  }

  void _onDown(PointerDownEvent e) {
    if (!_active || _pointer != null) return;
    _pointer = e.pointer;
    _down = e.position;
    _to(1, VesmoSprings.press);
  }

  void _onMove(PointerMoveEvent e) {
    if (e.pointer == _pointer && (e.position - _down).distance > kTouchSlop) _release(e);
  }

  void _release(PointerEvent e) {
    if (e.pointer != _pointer) return;
    _pointer = null;
    _to(0, VesmoSprings.release);
  }

  @override
  Widget build(BuildContext context) {
    final still = reduceMotion(context);
    return Listener(
      // Gaps inside a row (between texts) still count as pressing the row.
      behavior: HitTestBehavior.translucent,
      onPointerDown: _onDown,
      onPointerMove: _onMove,
      onPointerUp: _release,
      onPointerCancel: _release,
      child: AnimatedBuilder(
        animation: _c,
        child: widget.child,
        builder: (context, child) {
          final v = _c.value;
          Widget out = child!;
          if (widget.highlight) {
            out = DecoratedBox(
              position: DecorationPosition.foreground,
              decoration: BoxDecoration(color: Colors.white.withValues(alpha: .06 * v.clamp(0.0, 1.0))),
              child: out,
            );
          }
          return Transform.scale(scale: still ? 1 : 1 - (1 - widget.scale) * v, child: out);
        },
      ),
    );
  }
}
