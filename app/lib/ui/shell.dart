import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../state/providers.dart';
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

  static const _tabs = [
    ('Numbers', Icons.home_outlined, Icons.home_rounded),
    ('Orders', Icons.smartphone_outlined, Icons.smartphone),
    ('Wallet', Icons.account_balance_wallet_outlined, Icons.account_balance_wallet),
    ('Account', Icons.person_outline, Icons.person),
  ];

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
            Container(
              padding: const EdgeInsets.all(6),
              decoration: BoxDecoration(
                color: const Color(0xFF1A1A1A),
                borderRadius: BorderRadius.circular(28),
                border: Border.all(color: VesmoColors.line),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  for (var i = 0; i < _tabs.length; i++)
                    Tooltip(
                      message: _tabs[i].$1,
                      child: Semantics(
                        button: true,
                        selected: shell.currentIndex == i,
                        label: _tabs[i].$1,
                        child: InkWell(
                          borderRadius: BorderRadius.circular(22),
                          onTap: () => shell.goBranch(i, initialLocation: i == shell.currentIndex),
                          child: AnimatedContainer(
                            duration: const Duration(milliseconds: 180),
                            width: 54,
                            height: 44,
                            decoration: BoxDecoration(
                              color: shell.currentIndex == i ? VesmoColors.line : Colors.transparent,
                              borderRadius: BorderRadius.circular(22),
                            ),
                            child: Stack(clipBehavior: Clip.none, alignment: Alignment.center, children: [
                              Icon(shell.currentIndex == i ? _tabs[i].$3 : _tabs[i].$2,
                                  size: 21, color: shell.currentIndex == i ? VesmoColors.text : VesmoColors.muted),
                              if (i == 3 && supportDot)
                                Positioned(
                                  right: -3,
                                  top: -2,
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
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
