import 'package:material_ui/material_ui.dart';

import '../art/art.dart';
import '../art/coin_flow.dart';
import '../motion/springs.dart';
import '../theme.dart';

/// Onboarding art (style A), each page laid out in a 330 × 340 box at the
/// positions and depths of the approved mockup (motion.html).
const artSize = Size(330, 340);

/// Which page an art belongs to and the pager that moves it.
class OnboardingPageScope extends InheritedWidget {
  const OnboardingPageScope({super.key, required this.index, required this.pager, required super.child});
  final int index;
  final PageController pager;

  static OnboardingPageScope of(BuildContext context) => context.dependOnInheritedWidgetOfExactType<OnboardingPageScope>()!;

  /// How far this page is from the one showing: 0 showing, ±1 one page away.
  double get offset {
    final p = pager.hasClients && pager.position.haveDimensions ? pager.page ?? index.toDouble() : index.toDouble();
    return index - p;
  }

  @override
  bool updateShouldNotify(OnboardingPageScope old) => old.index != index || old.pager != pager;
}

/// Moves with the page at its own speed: [depth] above 1 is nearer (faster),
/// below 1 is further away (slower). Lives inside the 330-wide art box.
class ParallaxLayer extends StatelessWidget {
  const ParallaxLayer({super.key, required this.depth, required this.child});
  final double depth;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final scope = OnboardingPageScope.of(context);
    return AnimatedBuilder(
      animation: scope.pager,
      child: child,
      builder: (context, child) =>
          Transform.translate(offset: Offset(scope.offset * artSize.width * (depth - 1), 0), child: child),
    );
  }
}

/// Page 1's opening: objects pop in, then the words rise. One clock for all.
class IntroScope extends InheritedWidget {
  const IntroScope({super.key, required this.animation, required this.totalMs, required this.playing, required super.child});
  final Animation<double> animation;
  final int totalMs;
  final bool playing;

  @override
  bool updateShouldNotify(IntroScope old) => old.playing != playing;
}

/// Part of page 1's opening, [delayMs] after it starts. [pop] objects spring
/// up from below and grow; words just rise. The wrapper never changes shape.
class IntroItem extends StatelessWidget {
  const IntroItem({super.key, required this.delayMs, required this.child, this.pop = true});
  final int delayMs;
  final bool pop;
  final Widget child;

  static final _pop = SpringCurve(VesmoSprings.pop), _rise = SpringCurve(VesmoSprings.enter);
  static final _popMs = settleTime(VesmoSprings.pop).inMilliseconds, _riseMs = settleTime(VesmoSprings.enter).inMilliseconds;

  @override
  Widget build(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<IntroScope>();
    if (scope == null) return child;
    return AnimatedBuilder(
      animation: scope.animation,
      child: child,
      builder: (context, child) {
        var p = 1.0;
        if (scope.playing) {
          final local = ((scope.animation.value * scope.totalMs - delayMs) / (pop ? _popMs : _riseMs)).clamp(0.0, 1.0);
          p = (pop ? _pop : _rise).transform(local);
        }
        return Opacity(
          opacity: (p * 1.4).clamp(0.0, 1.0),
          child: Transform.translate(
            offset: Offset(0, (1 - p) * (pop ? 26 : 18)),
            child: Transform.scale(scale: pop ? .55 + .45 * p : 1, child: child),
          ),
        );
      },
    );
  }
}

Widget _layer(double left, double top, double depth, Widget child, {String? key}) => Positioned(
      left: left,
      top: top,
      child: ParallaxLayer(depth: depth, child: key == null ? child : KeyedSubtree(key: ValueKey(key), child: child)),
    );

Widget _box(List<Widget> layers) =>
    SizedBox.fromSize(size: artSize, child: Stack(clipBehavior: Clip.none, children: layers));

/// "A number for every app": the SIM card with apps floating around it.
class OnboardingArt1 extends StatelessWidget {
  const OnboardingArt1({super.key});
  @override
  Widget build(BuildContext context) => _box([
        _layer(-3, 2, .4, const Glow(size: 336)),
        _layer(72, 62, .6, key: 'layer-mark',
            const IntroItem(delayMs: 0, child: Floating(tilt: -8, period: Duration(milliseconds: 5200), child: SilverMark()))),
        _layer(22, 44, 1.35, key: 'layer-whatsapp',
            const IntroItem(delayMs: 70, child: Floating(child: BrandTile(Brand.whatsapp)))),
        _layer(252, 94, 1.6, const IntroItem(delayMs: 140, child: Floating(phase: .24, child: BrandTile(Brand.telegram)))),
        _layer(32, 244, 1.2, const IntroItem(delayMs: 210, child: Floating(phase: .48, child: BrandTile(Brand.google)))),
        _layer(250, 254, 1.5,
            const IntroItem(delayMs: 280, child: Floating(phase: .72, child: BrandTile(Brand.tiktok, size: 46)))),
      ]);
}

/// "Pick a country": flag coins and a code card whose digits land.
class OnboardingArt2 extends StatelessWidget {
  const OnboardingArt2({super.key, required this.landKey});

  /// Change it to make the code land again (each time the page is reached).
  final int landKey;

  @override
  Widget build(BuildContext context) => _box([
        _layer(-3, -8, .4, const Glow(size: 336)),
        _layer(26, 58, 1.45, const Floating(child: FlagCoin('gb'))),
        _layer(98, 22, 1.2, const Floating(phase: .24, child: FlagCoin('us'))),
        _layer(170, 18, .85, const Floating(phase: .48, child: FlagCoin('fr'))),
        _layer(242, 52, 1.3, const Floating(phase: .72, child: FlagCoin('id'))),
        _layer(26, 156, .7, _CodeCard(landKey: landKey)),
        _layer(262, 138, 1.15, const Floating(phase: .24, child: BrandTile(Brand.whatsapp, size: 42))),
      ]);
}

class _CodeCard extends StatelessWidget {
  const _CodeCard({required this.landKey});
  final int landKey;

  @override
  Widget build(BuildContext context) => Container(
        width: 278,
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 16),
        decoration: BoxDecoration(
          color: VesmoColors.panel,
          borderRadius: BorderRadius.circular(22),
          border: Border.all(color: VesmoColors.line),
          boxShadow: const [BoxShadow(color: Colors.black, blurRadius: 50, offset: Offset(0, 26), spreadRadius: -20)],
        ),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, mainAxisSize: MainAxisSize.min, children: [
          Text('Code from WhatsApp', style: ui(11.5, color: VesmoColors.muted)),
          const SizedBox(height: 4),
          // Shrinks rather than overflow with very large text settings.
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: _LandingCode('482 913', key: ValueKey(landKey), style: numberStyle(36, letterSpacing: 3)),
          ),
          const SizedBox(height: 6),
          Text('United Kingdom, arrived in 6 seconds', style: ui(11.5, color: VesmoColors.muted)),
        ]),
      );
}

/// The code's digits drop in one by one (220 ms, then 70 ms apart).
class _LandingCode extends StatefulWidget {
  const _LandingCode(this.code, {super.key, required this.style});
  final String code;
  final TextStyle style;
  @override
  State<_LandingCode> createState() => _LandingCodeState();
}

class _LandingCodeState extends State<_LandingCode> with SingleTickerProviderStateMixin {
  static const _startMs = 220, _staggerMs = 70;
  static final _settleMs = settleTime(VesmoSprings.digit).inMilliseconds;
  static final _curve = SpringCurve(VesmoSprings.digit);
  late final AnimationController _c = AnimationController(
    vsync: this,
    duration: Duration(milliseconds: _startMs + _staggerMs * (widget.code.length - 1) + _settleMs),
    value: 1,
  );
  bool _started = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    if (!reduceMotion(context)) _c.forward(from: 0);
  }

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
        animation: _c,
        builder: (context, _) {
          final elapsed = _c.value * _c.duration!.inMilliseconds;
          return Row(mainAxisSize: MainAxisSize.min, children: [
            for (var i = 0; i < widget.code.length; i++)
              Builder(builder: (context) {
                final p = _c.isCompleted
                    ? 1.0
                    : _curve.transform(((elapsed - _startMs - _staggerMs * i) / _settleMs).clamp(0.0, 1.0));
                return Opacity(
                  opacity: (p * 1.6).clamp(0.0, 1.0),
                  child: Transform.translate(
                    offset: Offset(0, (1 - p) * -16),
                    child: Transform.scale(scale: .7 + .3 * p, child: Text(widget.code[i], style: widget.style)),
                  ),
                );
              }),
          ]);
        },
      );
}

/// "No code? Your vCredits come back": coins flow into the balance coin.
class OnboardingArt3 extends StatelessWidget {
  const OnboardingArt3({super.key});
  @override
  Widget build(BuildContext context) => _box([
        _layer(
          33,
          5,
          .8,
          CoinFlowArt(
            pill: Container(
              padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 7),
              decoration: BoxDecoration(
                color: const Color(0xFF10291C),
                borderRadius: BorderRadius.circular(99),
                border: Border.all(color: const Color(0xFF1D4A33)),
              ),
              child: Text.rich(TextSpan(children: [
                TextSpan(text: '+V 302', style: numberStyle(13.5, color: VesmoColors.success)),
                TextSpan(text: ' back', style: ui(13, weight: 700, color: VesmoColors.success)),
              ])),
            ),
          ),
        ),
      ]);
}
