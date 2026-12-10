import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../state/providers.dart';
import 'theme.dart';

/// The tab scaffold with the floating pill menu from the reference design.
class AppShell extends ConsumerWidget {
  const AppShell({super.key, required this.shell});
  final StatefulNavigationShell shell;

  static const _tabs = [
    ('Numbers', Icons.home_outlined, Icons.home_rounded),
    ('Orders', Icons.smartphone_outlined, Icons.smartphone),
    ('Wallet', Icons.account_balance_wallet_outlined, Icons.account_balance_wallet),
    ('Account', Icons.person_outline, Icons.person),
  ];

  @override
  Widget build(BuildContext context, WidgetRef ref) {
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
                            child: Icon(shell.currentIndex == i ? _tabs[i].$3 : _tabs[i].$2,
                                size: 21, color: shell.currentIndex == i ? VesmoColors.text : VesmoColors.muted),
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
