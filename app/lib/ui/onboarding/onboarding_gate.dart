import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../state/onboarding.dart';
import '../../state/providers.dart';
import '../motion/springs.dart';
import '../theme.dart';
import 'onboarding_screen.dart';

enum _Stage { deciding, onboarding, leaving, app }

/// Sits above the router. On a first launch by someone signed out, shows
/// onboarding once; leaving it zooms away while the app grows in beneath,
/// then opens Register or Sign in if that's what was tapped.
class OnboardingGate extends ConsumerStatefulWidget {
  const OnboardingGate({super.key, required this.router, required this.child});
  final GoRouter router;
  final Widget child;

  @override
  ConsumerState<OnboardingGate> createState() => _OnboardingGateState();
}

class _OnboardingGateState extends ConsumerState<OnboardingGate> with SingleTickerProviderStateMixin, WidgetsBindingObserver {
  final _screen = GlobalKey<OnboardingScreenState>();
  late final AnimationController _leave = AnimationController.unbounded(vsync: this);
  _Stage _stage = _Stage.deciding;
  OnboardingExit? _exit;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _decide();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _leave.dispose();
    super.dispose();
  }

  Future<void> _decide() async {
    var show = false;
    try {
      // Signed-in people (a stored refresh token) never see it.
      show = !(await ref.read(onboardingStoreProvider).seen()) && (await ref.read(tokenStoreProvider).read()) == null;
    } catch (_) {
      show = false; // a broken keystore must never keep anyone out of the app
    }
    if (mounted) setState(() => _stage = show ? _Stage.onboarding : _Stage.app);
  }

  void _done(OnboardingExit exit) {
    if (_stage != _Stage.onboarding) return;
    _exit = exit;
    ref.read(onboardingStoreProvider).markSeen().catchError((Object _) {});
    if (reduceMotion(context)) {
      _finish();
      return;
    }
    setState(() => _stage = _Stage.leaving);
    _leave.value = 0;
    _leave.springTo(1, VesmoSprings.enter).whenCompleteOrCancel(() {
      if (mounted) _finish();
    });
  }

  void _finish() {
    setState(() => _stage = _Stage.app);
    final to = switch (_exit) {
      OnboardingExit.createAccount => '/register',
      OnboardingExit.signIn => '/sign-in',
      OnboardingExit.lookAround || null => null,
    };
    // After the app's first frame: pushing before its router is on screen
    // would leave nothing (no home) to go back to.
    if (to != null) WidgetsBinding.instance.addPostFrameCallback((_) => widget.router.push(to));
  }

  /// Android's back button goes to the previous onboarding page; on the first
  /// page it leaves the app as usual.
  @override
  Future<bool> didPopRoute() async {
    if (_stage != _Stage.onboarding) return false;
    return _screen.currentState?.previousPage() ?? false;
  }

  @override
  Widget build(BuildContext context) {
    if (_stage == _Stage.deciding) return const ColoredBox(color: VesmoColors.background);
    final showApp = _stage == _Stage.leaving || _stage == _Stage.app;
    final showOnboarding = _stage == _Stage.onboarding || _stage == _Stage.leaving;
    // Keyed, so neither the app nor onboarding is rebuilt from scratch as the
    // other comes and goes.
    return Stack(fit: StackFit.expand, children: [
      if (showApp)
        KeyedSubtree(
          key: const ValueKey('app'),
          child: AnimatedBuilder(
            animation: _leave,
            child: widget.child,
            builder: (context, child) =>
                Transform.scale(scale: _stage == _Stage.leaving ? .94 + .06 * _leave.value : 1, child: child),
          ),
        ),
      if (showOnboarding)
        KeyedSubtree(
          key: const ValueKey('onboarding'),
          child: AnimatedBuilder(
            animation: _leave,
            child: OnboardingScreen(key: _screen, onDone: _done),
            builder: (context, child) {
              final p = _stage == _Stage.leaving ? _leave.value : 0.0;
              return IgnorePointer(
                ignoring: _stage == _Stage.leaving,
                child: Opacity(
                  opacity: (1 - p * 1.5).clamp(0.0, 1.0),
                  child: Transform.scale(scale: 1 + .08 * p, child: child),
                ),
              );
            },
          ),
        ),
    ]);
  }
}
