import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../state/providers.dart';
import 'motion/pressable.dart';
import 'motion/springs.dart';
import 'theme.dart';

/// The tab scaffold with the floating pill menu from the reference design.
class AppShell extends ConsumerStatefulWidget {
  const AppShell({super.key, required this.shell});
  final StatefulNavigationShell shell;
  @override
  ConsumerState<AppShell> createState() => _AppShellState();
}

class _AppShellState extends ConsumerState<AppShell> {
  late final AppLifecycleListener _life;

  @override
  void initState() {
    super.initState();
    // Coming back to the app refreshes the account: balance and support replies.
    _life = AppLifecycleListener(onResume: () => ref.read(sessionProvider.notifier).refreshMe().ignore());
  }

  @override
  void dispose() {
    _life.dispose();
    super.dispose();
  }

  StatefulNavigationShell get shell => widget.shell;


  @override
  Widget build(BuildContext context) {
    final supportDot = ref.watch(sessionProvider.select((s) => (s.me?.supportUnread ?? 0) > 0));
    // "You were signed out" and similar session notices, shown on whichever tab is open.
    ref.listen(sessionProvider.select((s) => s.notice), (_, notice) {
      if (notice == null) return;
      ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(notice)));
      ref.read(sessionProvider.notifier).clearNotice();
    });
    return Scaffold(
      body: shell,
      extendBody: true,
      bottomNavigationBar: SafeArea(
        minimum: const EdgeInsets.only(bottom: 12),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            _TabBar(
              index: shell.currentIndex,
              supportDot: supportDot,
              onTap: (i) => shell.goBranch(i, initialLocation: i == shell.currentIndex),
            ),
          ],
        ),
      ),
    );
  }
}

const _tabs = [
  ('Numbers', Icons.home_outlined, Icons.home_rounded),
  ('Orders', Icons.smartphone_outlined, Icons.smartphone),
  ('Wallet', Icons.account_balance_wallet_outlined, Icons.account_balance_wallet),
  ('Account', Icons.person_outline, Icons.person),
];

/// The floating pill menu. The highlight slides to the tapped tab on a spring
/// and stretches a little while it moves.
class _TabBar extends StatefulWidget {
  const _TabBar({required this.index, required this.supportDot, required this.onTap});
  final int index;
  final bool supportDot;
  final ValueChanged<int> onTap;

  @override
  State<_TabBar> createState() => _TabBarState();
}

class _TabBarState extends State<_TabBar> with SingleTickerProviderStateMixin {
  static const _slot = 54.0, _gap = 6.0, _height = 44.0;
  late final AnimationController _pos = AnimationController.unbounded(vsync: this, value: widget.index.toDouble());

  @override
  void didUpdateWidget(_TabBar old) {
    super.didUpdateWidget(old);
    if (old.index == widget.index) return;
    if (reduceMotion(context)) {
      _pos.value = widget.index.toDouble();
    } else {
      _pos.springTo(widget.index.toDouble(), VesmoSprings.tab, velocity: _pos.velocity);
    }
  }

  @override
  void dispose() {
    _pos.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Container(
        key: const ValueKey('tab-bar'),
        padding: const EdgeInsets.all(6),
        decoration: BoxDecoration(
          color: const Color(0xFF1A1A1A),
          borderRadius: BorderRadius.circular(28),
          border: Border.all(color: VesmoColors.line),
        ),
        child: Stack(children: [
          AnimatedBuilder(
            animation: _pos,
            builder: (context, _) => Positioned(
              left: _pos.value * (_slot + _gap),
              top: 0,
              child: Transform.scale(
                scaleX: 1 + min(.3, _pos.velocity.abs() * .05),
                child: Container(
                  key: const ValueKey('tab-highlight'),
                  width: _slot,
                  height: _height,
                  decoration: BoxDecoration(color: const Color(0xFF2C2C2C), borderRadius: BorderRadius.circular(_height / 2)),
                ),
              ),
            ),
          ),
          Row(mainAxisSize: MainAxisSize.min, children: [
            for (var i = 0; i < _tabs.length; i++) ...[
              if (i > 0) const SizedBox(width: _gap),
              _tab(i),
            ],
          ]),
        ]),
      );

  Widget _tab(int i) {
    final on = widget.index == i;
    return Tooltip(
      message: _tabs[i].$1,
      child: Semantics(
        button: true,
        selected: on,
        label: _tabs[i].$1,
        child: Pressable(
          scale: .9,
          child: InkWell(
            borderRadius: BorderRadius.circular(_height / 2),
            onTap: () => widget.onTap(i),
            child: SizedBox(
              width: _slot,
              height: _height,
              child: Stack(clipBehavior: Clip.none, alignment: Alignment.center, children: [
                Icon(on ? _tabs[i].$3 : _tabs[i].$2, size: 21, color: on ? VesmoColors.text : const Color(0xFF7A7A7A)),
                if (i == 3 && widget.supportDot)
                  Positioned(
                    right: 13,
                    top: 8,
                    child: Container(
                      key: const ValueKey('account-tab-dot'),
                      width: 8,
                      height: 8,
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        color: VesmoColors.success,
                        border: Border.all(color: const Color(0xFF1A1A1A), width: 1.5),
                      ),
                    ),
                  ),
              ]),
            ),
          ),
        ),
      ),
    );
  }
}
