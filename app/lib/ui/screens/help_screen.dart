import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../config.dart';
import '../../state/providers.dart';
import '../motion/entrance.dart';
import '../art/empty_art.dart';
import '../widgets/empty_state.dart';
import '../theme.dart';
import '../widgets/error_view.dart';

/// Support topics, in the order customers pick them.
const supportTopics = {
  'number': 'A number or code',
  'payment': 'Payment or vCredits',
  'account': 'My account',
  'other': 'Something else',
};

const _statusWords = {'open': 'Waiting for us', 'answered': 'Replied', 'closed': 'Closed'};

const _faq = [
  (
    "My code didn't arrive",
    "Wait until the timer runs out: if no code comes, your vCredits go back automatically. You can also cancel the number "
        'before a code arrives. Some countries deliver codes more often; the success rate is shown next to each country.'
  ),
  (
    'The app says the number is already used',
    'Before a code arrives, open the number and tap "Number already used". Your vCredits come back straight away. Then try another country.'
  ),
  (
    'I paid but no vCredits came',
    'Korapay can take a few minutes to confirm. Open Wallet and pull down to refresh. If nothing has arrived after 30 minutes, '
        'message us with the time you paid.'
  ),
  (
    'Can I get my vCredits back as naira?',
    "No. vCredits are for buying numbers in Vesmo and can't be exchanged for money. If a code doesn't arrive, the vCredits for that number come back."
  ),
  ('How do I delete my account?', 'Open Account and tap Delete account.'),
];

/// Account → Help and support: answers first, then the customer's conversations.
class HelpScreen extends ConsumerStatefulWidget {
  const HelpScreen({super.key});
  @override
  ConsumerState<HelpScreen> createState() => _HelpScreenState();
}

class _HelpScreenState extends ConsumerState<HelpScreen> {
  List<SupportThread>? _threads;
  Object? _error;

  @override
  void initState() {
    super.initState();
    if (ref.read(sessionProvider).signedIn) _load();
  }

  Future<void> _load() async {
    try {
      final t = await ref.read(apiProvider).supportThreads();
      if (mounted) {
        setState(() {
          _threads = t;
          _error = null;
        });
      }
      ref.read(sessionProvider.notifier).refreshMe().ignore();
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  Future<void> _open(String location) async {
    await context.push(location);
    if (mounted) _load();
  }

  @override
  Widget build(BuildContext context) {
    final signedIn = ref.watch(sessionProvider.select((s) => s.signedIn));
    return Scaffold(
      appBar: AppBar(title: const Text('Help and support')),
      body: EntranceGroup(ready: _threads != null, child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 110),
        children: [
          _heading('Common questions'),
          Panel(
            child: Column(children: [
              for (final (q, a) in _faq)
                Theme(
                  data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
                  child: ExpansionTile(
                    title: Text(q, style: ui(14.5, weight: 500)),
                    iconColor: VesmoColors.muted,
                    collapsedIconColor: VesmoColors.faint,
                    childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 14),
                    expandedAlignment: Alignment.centerLeft,
                    children: [Text(a, style: ui(13.5, color: const Color(0xFFBDBDBD), height: 1.5))],
                  ),
                ),
            ]),
          ),
          const SizedBox(height: 8),
          if (!signedIn) _guest() else ..._conversations(),
        ],
      )),
      bottomNavigationBar: signedIn
          ? SafeArea(
              minimum: const EdgeInsets.fromLTRB(16, 0, 16, 16),
              child: Pressable(child: FilledButton(onPressed: () => _open('/help/new'), child: const Text('Message support'))),
            )
          : null,
    );
  }

  Widget _heading(String t) =>
      Padding(padding: const EdgeInsets.fromLTRB(4, 14, 4, 10), child: Text(t, style: ui(15, weight: 600)));

  Widget _guest() => Panel(
        padding: const EdgeInsets.all(16),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Text('Sign in to message support', style: ui(16, weight: 600)),
          const SizedBox(height: 6),
          Text('Your conversations stay in the app, next to your numbers.', style: ui(13.5, color: VesmoColors.muted)),
          const SizedBox(height: 14),
          Pressable(child: FilledButton(onPressed: () => context.push('/sign-in?next=/help'), child: const Text('Sign in'))),
          Pressable(child: TextButton(
            onPressed: () => ref.read(launcherProvider)(Uri(scheme: 'mailto', path: supportEmail)),
            child: Text('Or email $supportEmail'),
          )),
        ]),
      );

  List<Widget> _conversations() {
    final t = _threads;
    return [
      _heading('Your conversations'),
      if (t == null)
        _error != null
            ? ErrorView(error: _error!, onRetry: _load)
            : const Padding(padding: EdgeInsets.all(20), child: Center(child: CircularProgressIndicator()))
      else if (t.isEmpty)
        const Padding(
          padding: EdgeInsets.only(top: 6),
          child: EmptyState(
            art: ChatArt(),
            title: 'No conversations yet',
            body: 'Ask about a number, a payment or your account. We reply right here.',
          ),
        )
      else
        Entrance(
          index: 0,
          rise: false,
          child: Panel(child: Column(children: [for (var i = 0; i < t.length; i++) Entrance(index: i, child: _row(t[i]))])),
        ),
    ];
  }

  Widget _row(SupportThread t) {
    final last = t.lastMessage;
    final (bg, fg) = switch (t.status) {
      'answered' => (const Color(0xFF10291C), VesmoColors.success),
      'open' => (VesmoColors.raised, const Color(0xFFA3A3A3)),
      _ => (VesmoColors.raised, VesmoColors.faint),
    };
    return Pressable(scale: .985, highlight: true, child: InkWell(
      onTap: () => _open('/help/${t.id}'),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Row(children: [
          if (t.unread) ...[
            Container(
              key: ValueKey('unread-${t.id}'),
              width: 8,
              height: 8,
              decoration: const BoxDecoration(shape: BoxShape.circle, color: VesmoColors.success),
            ),
            const SizedBox(width: 10),
          ],
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(supportTopics[t.topic] ?? t.topic, style: ui(14.5, weight: 600)),
              if (last != null)
                Text(
                  '${last.fromSupport ? 'Support' : 'You'}: ${last.body}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: ui(12.5, color: VesmoColors.muted),
                ),
            ]),
          ),
          const SizedBox(width: 8),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
            decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(99)),
            child: Text(_statusWords[t.status] ?? t.status, style: ui(11, weight: 500, color: fg)),
          ),
        ]),
      ),
    ));
  }
}
