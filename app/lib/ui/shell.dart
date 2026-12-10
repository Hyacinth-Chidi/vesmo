import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import 'theme.dart';

/// The tab scaffold with the floating pill menu from the reference design.
class AppShell extends StatelessWidget {
  const AppShell({super.key, required this.shell});
  final StatefulNavigationShell shell;

  static const _tabs = [
    ('Numbers', Icons.home_outlined, Icons.home_rounded),
    ('Orders', Icons.smartphone_outlined, Icons.smartphone),
    ('Wallet', Icons.account_balance_wallet_outlined, Icons.account_balance_wallet),
    ('Account', Icons.person_outline, Icons.person),
  ];

  @override
  Widget build(BuildContext context) {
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

/// Stand-in for screens built in later tasks.
class PlaceholderScreen extends StatelessWidget {
  const PlaceholderScreen(this.title, {super.key});
  final String title;
  @override
  Widget build(BuildContext context) => Scaffold(appBar: AppBar(title: Text(title)), body: const SizedBox.shrink());
}
