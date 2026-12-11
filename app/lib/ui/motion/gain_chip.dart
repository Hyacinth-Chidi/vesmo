import 'package:material_ui/material_ui.dart';

import '../../format.dart';
import '../theme.dart';
import 'springs.dart';

/// A green "+V 302" that pops up beside the balance when it goes up, holds,
/// then fades away (about 2.4 s). Give it a new key to play it again.
class GainChip extends StatefulWidget {
  const GainChip({super.key, required this.amount});
  final int amount;

  @override
  State<GainChip> createState() => _GainChipState();
}

class _GainChipState extends State<GainChip> with SingleTickerProviderStateMixin {
  static const _lifeMs = 2400, _fadeMs = 300;
  static final _popMs = settleTime(VesmoSprings.pop).inMilliseconds;
  static final _pop = SpringCurve(VesmoSprings.pop);

  // Its life is a timer, not an animation: it must last as long with motion reduced.
  late final AnimationController _c = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: _lifeMs),
    animationBehavior: AnimationBehavior.preserve,
  )..forward();

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final still = reduceMotion(context);
    return AnimatedBuilder(
      animation: _c,
      builder: (context, child) {
        if (_c.isCompleted) return const SizedBox.shrink();
        final t = _c.value * _lifeMs;
        final p = still ? 1.0 : _pop.transform((t / _popMs).clamp(0.0, 1.0));
        final out = 1 - ((t - (_lifeMs - _fadeMs)) / _fadeMs).clamp(0.0, 1.0);
        return Opacity(
          opacity: ((p * 1.5).clamp(0.0, 1.0) * out).clamp(0.0, 1.0),
          child: Transform.translate(
            offset: Offset(0, (1 - p) * 12),
            child: Transform.scale(scale: .8 + .2 * p, child: child),
          ),
        );
      },
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 11, vertical: 5),
        decoration: BoxDecoration(
          color: const Color(0xFF10291C),
          borderRadius: BorderRadius.circular(99),
          border: Border.all(color: const Color(0xFF1D4A33)),
        ),
        child: Text(formatSigned(widget.amount), style: numberStyle(13, color: VesmoColors.success)),
      ),
    );
  }
}
