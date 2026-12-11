import 'package:material_ui/material_ui.dart';

import '../motion/springs.dart';

/// The SMS code. When it has just arrived ([animate]), its digits drop in one
/// by one; the real, selectable code is underneath the whole time, so it can
/// always be found and copied.
class CodeDigits extends StatefulWidget {
  const CodeDigits(this.code, {super.key, required this.style, required this.animate});
  final String code;
  final TextStyle style;
  final bool animate;

  @override
  State<CodeDigits> createState() => _CodeDigitsState();
}

class _CodeDigitsState extends State<CodeDigits> with SingleTickerProviderStateMixin {
  static const _startMs = 150, _staggerMs = 70;
  static final _settleMs = settleTime(VesmoSprings.digit).inMilliseconds;
  static final _curve = SpringCurve(VesmoSprings.digit);

  late final AnimationController _c = AnimationController(vsync: this);
  bool _dropping = false, _started = false;

  int get _totalMs => _startMs + _staggerMs * (widget.code.length - 1) + _settleMs;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    if (!widget.animate || reduceMotion(context) || widget.code.isEmpty) return;
    _dropping = true;
    _c.duration = Duration(milliseconds: _totalMs);
    _c.forward().whenCompleteOrCancel(() {
      if (mounted) setState(() => _dropping = false);
    });
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    // The real code keeps its place in the tree, so it is never rebuilt.
    return Stack(children: [
      Opacity(opacity: _dropping ? 0 : 1, child: SelectableText(widget.code, style: widget.style)),
      if (_dropping)
        Positioned.fill(
        child: AnimatedBuilder(
          animation: _c,
          builder: (context, _) {
            final elapsed = _c.value * _totalMs;
            return Row(key: const ValueKey('code-digits'), children: [
              for (var i = 0; i < widget.code.length; i++)
                Builder(builder: (context) {
                  final local = ((elapsed - _startMs - _staggerMs * i) / _settleMs).clamp(0.0, 1.0);
                  final p = _curve.transform(local);
                  return Opacity(
                    opacity: (p * 1.6).clamp(0.0, 1.0),
                    child: Transform.translate(
                      offset: Offset(0, (1 - p) * -22),
                      child: Transform.scale(scale: .7 + .3 * p, child: Text(widget.code[i], style: widget.style)),
                    ),
                  );
                }),
            ]);
          },
        ),
      ),
    ]);
  }
}
