import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../../format.dart';
import 'springs.dart';

/// A number that rolls digit by digit to a new value, like a counter.
/// Leading digits fold away (1,250 → 948 drops the "1,"). At rest, and when
/// the phone asks for less motion, it is a plain [Text].
class RollingNumber extends StatefulWidget {
  const RollingNumber(this.value, {super.key, required this.style, this.onGain});
  final int value;
  final TextStyle style;

  /// Called with the difference when [value] goes up (never on the first build).
  final ValueChanged<int>? onGain;

  @override
  State<RollingNumber> createState() => _RollingNumberState();
}

class _RollingNumberState extends State<RollingNumber> with SingleTickerProviderStateMixin {
  static const _staggerMs = 45;
  static final _settleMs = settleTime(VesmoSprings.digit).inMilliseconds;
  static final _curve = SpringCurve(VesmoSprings.digit);

  late final AnimationController _c = AnimationController(vsync: this);
  bool _rolling = false;
  List<int> _from = const [], _to = const [];
  int _fromLen = 0, _toLen = 0;

  int get _n => _to.length;
  int get _totalMs => _staggerMs * (_n - 1) + _settleMs;

  @override
  void didUpdateWidget(RollingNumber old) {
    super.didUpdateWidget(old);
    if (old.value == widget.value) return;
    if (widget.value > old.value && widget.onGain != null) {
      // Reported after this frame: the listener usually calls setState, which
      // isn't allowed while this widget is being rebuilt.
      final gain = widget.value - old.value, report = widget.onGain!;
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) report(gain);
      });
    }
    if (reduceMotion(context)) {
      _c.stop();
      _rolling = false;
      return;
    }
    final a = old.value.abs().toString(), b = widget.value.abs().toString();
    final n = max(a.length, b.length);
    _from = a.padLeft(n, '0').split('').map(int.parse).toList();
    _to = b.padLeft(n, '0').split('').map(int.parse).toList();
    _fromLen = a.length;
    _toLen = b.length;
    _rolling = true;
    _c.duration = Duration(milliseconds: _totalMs);
    _c.forward(from: 0).whenCompleteOrCancel(() {
      if (mounted && _c.isCompleted) setState(() => _rolling = false);
    });
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (!_rolling) return Text(groupDigits(widget.value), style: widget.style);
    final scale = MediaQuery.textScalerOf(context);
    final widths = [for (var d = 0; d <= 9; d++) _measure('$d', scale)];
    final digitW = widths.map((s) => s.width).reduce(max);
    final lineH = widths.first.height;
    final commaW = _measure(',', scale).width;
    return AnimatedBuilder(
      key: const ValueKey('rolling'),
      animation: _c,
      builder: (context, _) {
        final elapsed = _c.value * _totalMs;
        final cells = <Widget>[];
        double prevVisible = 0;
        for (var i = 0; i < _n; i++) {
          final local = ((elapsed - _staggerMs * i) / _settleMs).clamp(0.0, 1.0);
          final p = _curve.transform(local);
          final wasShown = i >= _n - _fromLen ? 1.0 : 0.0, isShown = i >= _n - _toLen ? 1.0 : 0.0;
          final visible = (wasShown + (isShown - wasShown) * local).clamp(0.0, 1.0);
          if (i > 0 && (_n - i) % 3 == 0) {
            // The comma shows when there's a digit to its left.
            cells.add(_fold(prevVisible, SizedBox(width: commaW, height: lineH, child: Text(',', style: widget.style))));
          }
          final digit = _from[i] + (_to[i] - _from[i]) * p;
          cells.add(_fold(visible, _column(digit, digitW, lineH)));
          prevVisible = visible;
        }
        return Row(mainAxisSize: MainAxisSize.min, children: cells);
      },
    );
  }

  Size _measure(String s, TextScaler scale) {
    final tp = TextPainter(text: TextSpan(text: s, style: widget.style), textDirection: TextDirection.ltr, textScaler: scale)
      ..layout();
    final size = tp.size;
    tp.dispose();
    return size;
  }

  Widget _fold(double visible, Widget child) => Opacity(
        opacity: visible,
        child: ClipRect(child: Align(alignment: Alignment.centerLeft, widthFactor: visible, child: child)),
      );

  /// One digit wheel: 0–9 stacked, slid so [digit] (fractional while rolling) shows.
  Widget _column(double digit, double width, double lineH) => SizedBox(
        width: width,
        height: lineH,
        child: ClipRect(
          child: OverflowBox(
            alignment: Alignment.topCenter,
            maxHeight: lineH * 10,
            child: Transform.translate(
              offset: Offset(0, -digit * lineH),
              child: Column(children: [
                for (var d = 0; d <= 9; d++)
                  SizedBox(height: lineH, child: Center(child: Text('$d', style: widget.style))),
              ]),
            ),
          ),
        ),
      );
}
