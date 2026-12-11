import 'package:material_ui/material_ui.dart';

import 'springs.dart';

const _maxItems = 11, _firstDelayMs = 60, _staggerMs = 42;

/// Plays a list's entrance once: the first time [ready] is true (its data has
/// arrived), the [Entrance] items below rise 18 px and fade in, 42 ms apart.
/// Never replays on rebuilds, refreshes or scrolling.
class EntranceGroup extends StatefulWidget {
  const EntranceGroup({super.key, required this.ready, required this.child});
  final bool ready;
  final Widget child;

  @override
  State<EntranceGroup> createState() => _EntranceGroupState();
}

class _EntranceGroupState extends State<EntranceGroup> with SingleTickerProviderStateMixin {
  static final _settleMs = settleTime(VesmoSprings.enter).inMilliseconds;
  static final _totalMs = _firstDelayMs + _staggerMs * (_maxItems - 1) + _settleMs;

  late final AnimationController _c = AnimationController(vsync: this, duration: Duration(milliseconds: _totalMs));
  bool _started = false, _playing = false;

  void _maybePlay() {
    if (_started || !widget.ready) return;
    _started = true;
    if (reduceMotion(context)) return;
    _playing = true;
    _c.forward(from: 0).whenCompleteOrCancel(() {
      if (mounted) setState(() => _playing = false);
    });
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _maybePlay();
  }

  @override
  void didUpdateWidget(EntranceGroup old) {
    super.didUpdateWidget(old);
    _maybePlay();
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      _EntranceScope(animation: _c, playing: _playing, totalMs: _totalMs, settleMs: _settleMs, child: widget.child);
}

class _EntranceScope extends InheritedWidget {
  const _EntranceScope({
    required this.animation,
    required this.playing,
    required this.totalMs,
    required this.settleMs,
    required super.child,
  });
  final Animation<double> animation;
  final bool playing;
  final int totalMs, settleMs;

  @override
  bool updateShouldNotify(_EntranceScope old) => old.playing != playing;
}

/// One item of an [EntranceGroup]. Items past the 11th, or outside a playing
/// group, show as they are. Taps work throughout.
class Entrance extends StatelessWidget {
  const Entrance({super.key, required this.index, required this.child, this.rise = true});
  final int index;
  final Widget child;

  /// False for a list panel: it only fades in, with its first row.
  final bool rise;

  static final _curve = SpringCurve(VesmoSprings.enter);

  @override
  Widget build(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<_EntranceScope>();
    if (scope == null || index >= _maxItems) return child;
    final delay = _firstDelayMs + _staggerMs * index;
    // The same wrapper before, during and after the entrance: swapping it for
    // the bare child would rebuild the row from scratch (and lose its state).
    return AnimatedBuilder(
      animation: scope.animation,
      child: child,
      builder: (context, child) {
        final elapsed = scope.animation.value * scope.totalMs;
        final p = scope.playing ? _curve.transform(((elapsed - delay) / scope.settleMs).clamp(0.0, 1.0)) : 1.0;
        final faded = Opacity(opacity: (p * 1.3).clamp(0.0, 1.0), child: child);
        return rise ? Transform.translate(offset: Offset(0, (1 - p) * 18), child: faded) : faded;
      },
    );
  }
}
