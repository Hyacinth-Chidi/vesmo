import 'package:material_ui/material_ui.dart';

import 'springs.dart';

/// Springs its child up into place once (rise 30 px, scale .9 → 1, fade in)
/// when [animate] is true at first build; otherwise shows it still.
class PopIn extends StatefulWidget {
  const PopIn({super.key, required this.animate, required this.child});
  final bool animate;
  final Widget child;

  @override
  State<PopIn> createState() => _PopInState();
}

class _PopInState extends State<PopIn> with SingleTickerProviderStateMixin {
  late final AnimationController _c = AnimationController.unbounded(vsync: this, value: 1);
  bool _started = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    if (widget.animate && !reduceMotion(context)) {
      _c.value = 0;
      _c.springTo(1, VesmoSprings.pop);
    }
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
        animation: _c,
        child: widget.child,
        builder: (context, child) {
          final p = _c.value;
          // Always the same wrapper (identity at rest): dropping it would
          // rebuild the child from scratch and replay anything inside it.
          return Opacity(
            opacity: (p * 1.8).clamp(0.0, 1.0),
            child: Transform.translate(
              offset: Offset(0, (1 - p) * 30),
              child: Transform.scale(scale: .9 + .1 * p, child: child),
            ),
          );
        },
      );
}
