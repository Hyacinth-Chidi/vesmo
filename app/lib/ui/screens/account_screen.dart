import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../config.dart';
import '../../state/providers.dart';
import '../theme.dart';
import '../widgets/vesmo_scroll_view.dart';
import '../widgets/error_view.dart';
import 'delete_account_sheet.dart';

/// The Account tab: who is signed in, sign out, help and the legal pages.
class AccountScreen extends ConsumerWidget {
  const AccountScreen({super.key});

  Future<void> _open(BuildContext context, WidgetRef ref, Uri uri) async {
    final messenger = ScaffoldMessenger.of(context);
    final ok = await ref.read(launcherProvider)(uri);
    if (!ok) messenger.showSnackBar(SnackBar(content: Text("Couldn't open ${uri.scheme == 'mailto' ? uri.path : uri}.")));
  }

  Future<void> _signOut(BuildContext context, WidgetRef ref) async {
    final yes = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Sign out of Vesmo?'),
        content: const Text('Your vCredits and numbers stay in your account. Sign in again any time to use them.'),
        actions: [
          Pressable(child: TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Stay signed in'))),
          Pressable(child: FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Sign out'),
          )),
        ],
      ),
    );
    if (yes == true) await ref.read(sessionProvider.notifier).signOut();
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(sessionProvider);
    final me = session.me;
    return Scaffold(
      body: VesmoScrollView(
        title: 'Account',
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 120),
        children: [
          if (!session.signedIn) ...[
            Text('Sign in to buy numbers and keep your vCredits safe.', style: ui(15, color: VesmoColors.muted)),
            const SizedBox(height: 16),
            Pressable(child: FilledButton(onPressed: () => context.push('/sign-in?next=/account'), child: const Text('Sign in'))),
            const SizedBox(height: 10),
            Pressable(child: OutlinedButton(onPressed: () => context.push('/register'), child: const Text('Create an account'))),
          ] else ...[
            Panel(
              padding: const EdgeInsets.all(16),
              child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                if (me != null && me.name.isNotEmpty) ...[
                  Text(me.name, style: ui(18, weight: 600)),
                  const SizedBox(height: 2),
                ],
                Text(me?.email ?? '', style: ui(14, color: VesmoColors.muted)),
                const SizedBox(height: 12),
                if (me?.emailVerified ?? false)
                  Row(children: [
                    const Icon(Icons.verified_rounded, size: 18, color: VesmoColors.success),
                    const SizedBox(width: 6),
                    Text('Email verified', style: ui(13, weight: 500, color: VesmoColors.success)),
                  ])
                else
                  Pressable(child: OutlinedButton(
                    style: OutlinedButton.styleFrom(minimumSize: const Size(0, 42)),
                    onPressed: () => context.push('/verify-email?next=/account'),
                    child: const Text('Verify email'),
                  )),
              ]),
            ),
          ],
          const SizedBox(height: 22),
          Panel(
            child: Column(children: [
              _link(Icons.support_agent_outlined, 'Help and support', 'Questions and messages', () => context.push('/help'),
                  dot: (me?.supportUnread ?? 0) > 0),
              _link(Icons.description_outlined, 'Terms', null, () => _open(context, ref, Uri.parse(termsUrl))),
              _link(Icons.lock_outline, 'Privacy', null, () => _open(context, ref, Uri.parse(privacyUrl))),
              if (session.signedIn)
                _link(Icons.logout_rounded, 'Sign out', null, () => _signOut(context, ref), color: VesmoColors.danger),
              if (session.signedIn)
                _link(Icons.close_rounded, 'Delete account', null, () => showDeleteAccountSheet(context), color: VesmoColors.danger),
            ]),
          ),
          const SizedBox(height: 20),
          Center(child: Text('Version $appVersion', style: ui(12, color: VesmoColors.faint))),
        ],
      ),
    );
  }

  Widget _link(IconData icon, String label, String? detail, VoidCallback onTap, {Color color = VesmoColors.text, bool dot = false}) =>
      Pressable(scale: .985, highlight: true, child: ListTile(
        leading: Icon(icon, color: color, size: 21),
        title: Text(label, style: ui(15, weight: 500, color: color)),
        subtitle: detail == null ? null : Text(detail, style: ui(12, color: VesmoColors.muted)),
        trailing: Row(mainAxisSize: MainAxisSize.min, children: [
          if (dot)
            Container(
              key: const ValueKey('support-dot'),
              width: 8,
              height: 8,
              margin: const EdgeInsets.only(right: 8),
              decoration: const BoxDecoration(shape: BoxShape.circle, color: VesmoColors.success),
            ),
          const Icon(Icons.chevron_right_rounded, color: VesmoColors.faint),
        ]),
        onTap: onTap,
      ));
}
