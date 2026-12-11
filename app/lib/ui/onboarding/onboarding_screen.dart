import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../motion/springs.dart';
import '../theme.dart';
import 'onboarding_art.dart';

/// How someone left onboarding.
enum OnboardingExit { lookAround, createAccount, signIn }

/// First-launch onboarding: three pages in style A with depth, stretching
/// dots, and "Next" turning into "Create an account" on the last page.
class OnboardingScreen extends StatefulWidget {
  const OnboardingScreen({super.key, required this.onDone});
  final ValueChanged<OnboardingExit> onDone;

  @override
  State<OnboardingScreen> createState() => OnboardingScreenState();
}

/// Public so the gate can send Android's back button here.
class OnboardingScreenState extends State<OnboardingScreen> with SingleTickerProviderStateMixin {
  static const _last = 2;
  static final _introMs =
      max(280 + settleTime(VesmoSprings.pop).inMilliseconds, 330 + settleTime(VesmoSprings.enter).inMilliseconds);

  final _pager = PageController();
  late final AnimationController _intro = AnimationController(vsync: this, duration: Duration(milliseconds: _introMs));
  bool _introPlaying = false, _started = false;

  /// The page we're heading to, so fast taps on Next never skip past the end.
  int _target = 0;

  /// Bumped each time page 2 is reached, so its code lands again.
  int _landKey = 0;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_started) return;
    _started = true;
    if (reduceMotion(context)) return;
    _introPlaying = true;
    _intro.forward().whenCompleteOrCancel(() {
      if (mounted) setState(() => _introPlaying = false);
    });
  }

  @override
  void dispose() {
    _pager.dispose();
    _intro.dispose();
    super.dispose();
  }

  double get _page => _pager.hasClients && _pager.position.haveDimensions ? _pager.page ?? 0 : 0;

  /// Goes back a page; false on the first page (so back can leave the app).
  bool previousPage() {
    final p = _page.round();
    if (p <= 0) return false;
    _go(p - 1);
    return true;
  }

  void _next() {
    if (_target >= _last) return;
    _go(_target + 1);
  }

  void _go(int page) {
    _target = page;
    if (reduceMotion(context)) {
      _pager.jumpToPage(page);
    } else {
      _pager.animateToPage(page, duration: settleTime(VesmoSprings.pager), curve: SpringCurve(VesmoSprings.pager));
    }
  }

  void _onPageChanged(int page) {
    _target = page;
    if (page == 1) setState(() => _landKey++);
  }

  @override
  Widget build(BuildContext context) {
    final insets = MediaQuery.paddingOf(context);
    final footer = 26 + insets.bottom + 6 + 18 + 100.0;
    final pages = [
      (const OnboardingArt1(), 'A number for every app that needs to text you.',
          'WhatsApp, Telegram, Google and hundreds more. Your own number stays private.', 1.0),
      (OnboardingArt2(landKey: _landKey), 'Pick a country. The code shows up in seconds.',
          'See the price and how often codes arrive before you buy.', 1.1),
      (const OnboardingArt3(), 'No code? Your vCredits come back.',
          'Pay in naira. No code in time means an automatic refund.', 1.1),
    ];
    return Scaffold(
      backgroundColor: VesmoColors.background,
      body: IntroScope(
        animation: _intro,
        totalMs: _introMs,
        playing: _introPlaying,
        child: Stack(children: [
          PageView(
            controller: _pager,
            physics: const _PagerPhysics(parent: BouncingScrollPhysics()),
            onPageChanged: _onPageChanged,
            children: [
              for (var i = 0; i < pages.length; i++)
                _Page(
                  index: i,
                  pager: _pager,
                  art: pages[i].$1,
                  title: pages[i].$2,
                  body: pages[i].$3,
                  copyDepth: pages[i].$4,
                  intro: i == 0,
                  top: insets.top + 44,
                  bottom: footer + 18,
                ),
            ],
          ),
          AnimatedBuilder(
            animation: _pager,
            builder: (context, _) {
              final page = _page;
              final t = (page - 1).clamp(0.0, 1.0);
              final lastReady = (page - _last).abs() < .01;
              return Stack(children: [
                Positioned(
                  top: insets.top + 6,
                  right: 12,
                  child: IgnorePointer(
                    ignoring: t > .5,
                    child: Opacity(
                      opacity: 1 - t,
                      child: Pressable(
                        scale: .94,
                        child: TextButton(
                          onPressed: () => widget.onDone(OnboardingExit.lookAround),
                          child: Text('Skip', style: ui(14, weight: 500, color: VesmoColors.muted)),
                        ),
                      ),
                    ),
                  ),
                ),
                Positioned(
                  left: 26,
                  right: 26,
                  bottom: 26 + insets.bottom,
                  child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
                    _Dots(page: page, count: pages.length),
                    const SizedBox(height: 18),
                    SizedBox(
                      height: 100,
                      child: Stack(children: [
                        Positioned(
                          left: 0,
                          right: 0,
                          top: 0,
                          child: IgnorePointer(
                            ignoring: page >= _last - .5,
                            child: Opacity(
                              opacity: 1 - t,
                              child: Pressable(child: FilledButton(onPressed: _next, child: const Text('Next'))),
                            ),
                          ),
                        ),
                        Positioned(
                          left: 0,
                          right: 0,
                          top: 0,
                          // Only once the last page has fully arrived: fast taps on Next
                          // must never land on "Create an account" underneath.
                          child: IgnorePointer(
                            ignoring: !lastReady,
                            child: Opacity(
                              opacity: t,
                              child: Transform.translate(
                                offset: Offset(0, (1 - t) * 10),
                                child: Column(mainAxisSize: MainAxisSize.min, children: [
                                  Pressable(
                                    child: FilledButton(
                                      onPressed: () => widget.onDone(OnboardingExit.createAccount),
                                      child: const Text('Create an account'),
                                    ),
                                  ),
                                  const SizedBox(height: 6),
                                  // One line; shrinks rather than overflow with very large text.
                                  FittedBox(fit: BoxFit.scaleDown, child: Row(mainAxisSize: MainAxisSize.min, children: [
                                    Pressable(
                                      scale: .94,
                                      child: TextButton(
                                        onPressed: () => widget.onDone(OnboardingExit.signIn),
                                        child: const Text('I have an account'),
                                      ),
                                    ),
                                    Text('·', style: ui(14, color: VesmoColors.faint)),
                                    Pressable(
                                      scale: .94,
                                      child: TextButton(
                                        onPressed: () => widget.onDone(OnboardingExit.lookAround),
                                        child: const Text('Look around first'),
                                      ),
                                    ),
                                  ])),
                                ]),
                              ),
                            ),
                          ),
                        ),
                      ]),
                    ),
                  ]),
                ),
              ]);
            },
          ),
        ]),
      ),
    );
  }
}

/// iPhone paging: bouncy at the ends, settling on the pager spring.
class _PagerPhysics extends ScrollPhysics {
  const _PagerPhysics({super.parent});

  @override
  _PagerPhysics applyTo(ScrollPhysics? ancestor) => _PagerPhysics(parent: buildParent(ancestor));

  @override
  SpringDescription get spring => VesmoSprings.pager;
}

class _Page extends StatelessWidget {
  const _Page({
    required this.index,
    required this.pager,
    required this.art,
    required this.title,
    required this.body,
    required this.copyDepth,
    required this.intro,
    required this.top,
    required this.bottom,
  });
  final int index;
  final PageController pager;
  final Widget art;
  final String title, body;
  final double copyDepth, top, bottom;
  final bool intro;

  @override
  Widget build(BuildContext context) {
    final width = MediaQuery.sizeOf(context).width;
    Widget words(Widget w, int delay) => intro ? IntroItem(delayMs: delay, pop: false, child: w) : w;
    return OnboardingPageScope(
      index: index,
      pager: pager,
      child: Builder(builder: (context) {
        final scope = OnboardingPageScope.of(context);
        return AnimatedBuilder(
          animation: pager,
          builder: (context, child) {
            final rel = scope.offset;
            return Opacity(opacity: (1 - rel.abs() * 1.15).clamp(0.0, 1.0), child: child);
          },
          child: Padding(
            padding: EdgeInsets.only(top: top, bottom: bottom),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Expanded(child: ExcludeSemantics(child: Center(child: FittedBox(child: art)))),
              const SizedBox(height: 12),
              AnimatedBuilder(
                animation: pager,
                builder: (context, child) =>
                    Transform.translate(offset: Offset(scope.offset * width * (copyDepth - 1), 0), child: child),
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 26),
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    words(Text(title, style: ui(27, weight: 500, height: 1.12).copyWith(letterSpacing: -.5)), 260),
                    const SizedBox(height: 10),
                    words(Text(body, style: ui(14, color: const Color(0xFFA3A3A3), height: 1.5)), 330),
                  ]),
                ),
              ),
            ]),
          ),
        );
      }),
    );
  }
}

class _Dots extends StatelessWidget {
  const _Dots({required this.page, required this.count});
  final double page;
  final int count;

  @override
  Widget build(BuildContext context) => Row(children: [
        for (var j = 0; j < count; j++) ...[
          if (j > 0) const SizedBox(width: 6),
          Builder(builder: (context) {
            final a = max(0.0, 1 - (page - j).abs());
            return Container(
              width: 6 + 16 * a,
              height: 6,
              decoration: BoxDecoration(
                color: Color.lerp(const Color(0xFF3A3A3A), VesmoColors.text, a),
                borderRadius: BorderRadius.circular(3),
              ),
            );
          }),
        ],
      ]);
}
