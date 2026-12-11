import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../names.dart';
import '../../state/providers.dart';
import '../motion/entrance.dart';
import '../motion/rolling_number.dart';
import '../art/empty_art.dart';
import '../widgets/empty_state.dart';
import '../theme.dart';
import '../widgets/vesmo_scroll_view.dart';
import '../widgets/error_view.dart';
import '../widgets/form_bits.dart';
import '../widgets/v_coin.dart';

const _kindWords = {
  'topup': 'vCredits bought',
  'purchase': 'Number bought',
  'refund': 'Refund',
  'bonus': 'Bonus',
  'reversal': 'Payment reversed',
  'adjustment': 'Adjustment',
};

/// The Wallet tab: balance, credit packs paid with Korapay, and credit history.
class WalletScreen extends ConsumerStatefulWidget {
  const WalletScreen({super.key});
  @override
  ConsumerState<WalletScreen> createState() => _WalletScreenState();
}

class _WalletScreenState extends ConsumerState<WalletScreen> {
  List<Pack>? _packs;
  List<LedgerEntry>? _ledger;
  Object? _error;
  int? _buying;
  bool _checking = false, _stillPending = false;
  late final AppLifecycleListener _life;

  @override
  void initState() {
    super.initState();
    _life = AppLifecycleListener(onResume: () {
      if (ref.read(pendingPaymentProvider) != null) _check();
    });
    if (ref.read(sessionProvider).signedIn) _load();
  }

  @override
  void dispose() {
    _life.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    final api = ref.read(apiProvider);
    try {
      final (packs, ledger) = await (api.packs(), api.ledger()).wait;
      if (!mounted) return;
      setState(() {
        _packs = packs;
        _ledger = ledger;
        _error = null;
      });
    } on ParallelWaitError<(List<Pack>?, List<LedgerEntry>?), (AsyncError?, AsyncError?)> catch (e) {
      if (mounted) setState(() => _error = e.errors.$1?.error ?? e.errors.$2?.error ?? e);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  Future<void> _reloadLedger() async {
    try {
      final l = await ref.read(apiProvider).ledger();
      if (mounted) setState(() => _ledger = l);
    } catch (_) {/* the list keeps its last good copy */}
  }

  Future<void> _askToVerify() async {
    final go = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Verify your email to buy vCredits'),
        content: const Text('We sent a 6-digit code to your email when you signed up. Enter it to unlock buying vCredits.'),
        actions: [
          Pressable(child: TextButton(onPressed: () => Navigator.pop(ctx, false), child: const Text('Not now'))),
          Pressable(child: FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Verify email'),
          )),
        ],
      ),
    );
    if (go == true && mounted) context.push('/verify-email?next=/wallet');
  }

  Future<void> _buy(Pack p) async {
    final me = ref.read(sessionProvider).me;
    if (me != null && !me.emailVerified) return _askToVerify();
    final messenger = ScaffoldMessenger.of(context);
    setState(() => _buying = p.id);
    try {
      final pay = await ref.read(apiProvider).startKorapay(p.id);
      ref.read(pendingPaymentProvider.notifier).set(pay);
      if (mounted) setState(() => _stillPending = false);
      final url = pay.checkoutUrl;
      final opened = url != null && await ref.read(launcherProvider)(Uri.parse(url));
      if (!opened) messenger.showSnackBar(const SnackBar(content: Text("Couldn't open the Korapay payment page. Try again.")));
    } on ApiException catch (e) {
      if (e.code == 'email_unverified') {
        if (mounted) await _askToVerify();
      } else {
        messenger.showSnackBar(SnackBar(content: Text(errorText(e))));
      }
    } catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(errorText(e))));
    } finally {
      if (mounted) setState(() => _buying = null);
    }
  }

  Future<void> _check() async {
    final pending = ref.read(pendingPaymentProvider);
    if (pending == null || _checking) return;
    final messenger = ScaffoldMessenger.of(context);
    setState(() => _checking = true);
    try {
      final p = await ref.read(apiProvider).checkPayment(pending.id);
      switch (p.status) {
        case 'succeeded':
          ref.read(pendingPaymentProvider.notifier).clear();
          _stillPending = false;
          messenger.showSnackBar(SnackBar(content: Text('${formatCredits(p.creditsGranted ?? 0)} added')));
          ref.read(sessionProvider.notifier).refreshMe().ignore();
          _reloadLedger();
        case 'pending':
          _stillPending = true;
        default:
          ref.read(pendingPaymentProvider.notifier).clear();
          _stillPending = false;
          messenger.showSnackBar(const SnackBar(content: Text("Payment didn't go through.")));
      }
    } catch (e) {
      _stillPending = true;
      messenger.showSnackBar(SnackBar(content: Text(errorText(e))));
    } finally {
      if (mounted) setState(() => _checking = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(sessionProvider.select((s) => s.signedIn), (was, now) {
      if (now && was != true) {
        _load();
      } else if (!now) {
        ref.read(pendingPaymentProvider.notifier).clear();
        setState(() {
          _packs = null;
          _ledger = null;
          _stillPending = false;
        });
      }
    });
    final session = ref.watch(sessionProvider);
    return Scaffold(
      body: EntranceGroup(ready: _ledger != null, child: !session.signedIn ? _guest() : _signedIn(session.me?.balance ?? 0)),
    );
  }

  Widget _guest() => VesmoScrollView(
        title: 'Wallet',
        children: [
          Padding(
          padding: const EdgeInsets.fromLTRB(14, 48, 14, 0),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            const CoinsArt(),
            const SizedBox(height: 12),
            Text('Sign in to buy vCredits', style: ui(18, weight: 600), textAlign: TextAlign.center),
            const SizedBox(height: 8),
            Text('vCredits pay for numbers. Buy them once, use them any time.',
                style: ui(14, color: VesmoColors.muted), textAlign: TextAlign.center),
            const SizedBox(height: 20),
            Pressable(child: FilledButton(onPressed: () => context.push('/sign-in?next=/wallet'), child: const Text('Sign in'))),
          ]),
        ),
        ],
      );

  Widget _signedIn(int balance) {
    final pending = ref.watch(pendingPaymentProvider);
    return VesmoScrollView(
      title: 'Wallet',
      onRefresh: () async {
        await Future.wait([_load(), ref.read(sessionProvider.notifier).refreshMe()]);
      },
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 120),
      children: [
          Text('Your vCredits', style: ui(13, color: VesmoColors.muted)),
          const SizedBox(height: 6),
          Row(children: [
            const VCoin(size: 32),
            const SizedBox(width: 10),
            RollingNumber(balance, key: ValueKey(ref.read(sessionProvider).me?.id), style: numberStyle(30)),
            const SizedBox(width: 8),
            Padding(padding: const EdgeInsets.only(top: 8), child: Text('vCredits', style: ui(17, color: VesmoColors.faint))),
          ]),
          if (pending != null && _stillPending) ...[
            const SizedBox(height: 16),
            Panel(
              padding: const EdgeInsets.all(14),
              child: Row(children: [
                Expanded(child: Text('Waiting for Korapay to confirm your payment…', style: ui(14, weight: 500))),
                const SizedBox(width: 10),
                Pressable(child: OutlinedButton(
                  style: OutlinedButton.styleFrom(minimumSize: const Size(0, 40)),
                  onPressed: _checking ? null : _check,
                  child: const Text('Check again'),
                )),
              ]),
            ),
          ],
          const SizedBox(height: 26),
          Text('Buy vCredits', style: ui(15, weight: 600)),
          const SizedBox(height: 10),
          if (_packs == null)
            _error != null
                ? ErrorView(error: _error!, onRetry: _load)
                : const Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator()))
          else
            for (final p in _packs!) Padding(padding: const EdgeInsets.only(bottom: 8), child: _pack(p)),
          const SizedBox(height: 18),
          Text('History', style: ui(15, weight: 600)),
          const SizedBox(height: 10),
          if (_ledger != null && _ledger!.isEmpty)
            const Padding(
              padding: EdgeInsets.only(top: 6),
              child: EmptyState(
                art: CoinsArt(),
                title: 'No payments yet',
                body: 'Top-ups, purchases and refunds show up here.',
              ),
            )
          else if (_ledger != null)
            Entrance(
              index: 0,
              rise: false,
              child: Panel(child: Column(children: [
                for (var i = 0; i < _ledger!.length; i++) Entrance(index: i, child: _entry(_ledger![i])),
              ])),
            ),
      ],
    );
  }

  Widget _pack(Pack p) => Panel(
        key: const ValueKey('pack'),
        padding: const EdgeInsets.fromLTRB(16, 12, 12, 12),
        child: Row(children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Wrap(spacing: 8, crossAxisAlignment: WrapCrossAlignment.center, children: [
                VAmount(groupDigits(p.credits), coin: 22, gap: 7, style: numberStyle(17)),
                if (p.badge.isNotEmpty)
                  Container(
                    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                    decoration: BoxDecoration(color: VesmoColors.raised, borderRadius: BorderRadius.circular(99)),
                    child: Text(p.badge, style: ui(11, weight: 600)),
                  ),
              ]),
              const SizedBox(height: 2),
              Text(formatNaira(p.korapayKobo), style: ui(13, color: VesmoColors.muted)),
            ]),
          ),
          Pressable(child: FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(84, 42)),
            onPressed: _buying != null ? null : () => _buy(p),
            child: _buying == p.id
                ? const SizedBox(width: 16, height: 16, child: CircularProgressIndicator(strokeWidth: 2))
                : const Text('Buy'),
          )),
        ]),
      );

  Widget _entry(LedgerEntry e) => Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Row(children: [
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(_kindWords[e.kind] ?? prettyName(e.kind), style: ui(14, weight: 500)),
              const SizedBox(height: 2),
              Text(formatWhen(e.createdAt, now: ref.read(clockProvider)()), style: ui(12, color: VesmoColors.faint)),
            ]),
          ),
          Text(
            formatSigned(e.amount),
            style: numberStyle(15, color: e.amount > 0 ? VesmoColors.success : VesmoColors.text),
          ),
        ]),
      );
}
