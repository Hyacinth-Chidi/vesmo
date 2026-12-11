import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import 'package:uuid/uuid.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../state/providers.dart';
import '../motion/sheet.dart';
import '../theme.dart';
import '../widgets/form_bits.dart';
import '../widgets/v_coin.dart';
import 'forgot_password_screen.dart';
import 'register_screen.dart';
import 'verify_email_screen.dart';
import 'sign_in_screen.dart';

/// Opens the buy sheet for one service in one country.
Future<void> showConfirmSheet(BuildContext context, {required Service service, required Country country}) =>
    showVesmoSheet<void>(context, builder: (_) => ConfirmSheet(service: service, country: country));

class ConfirmSheet extends ConsumerStatefulWidget {
  const ConfirmSheet({super.key, required this.service, required this.country});
  final Service service;
  final Country country;
  @override
  ConsumerState<ConfirmSheet> createState() => _ConfirmSheetState();
}

class _ConfirmSheetState extends ConsumerState<ConfirmSheet> {
  /// One key per sheet: retries of this sheet can never buy twice.
  final String _key = const Uuid().v4();
  late int _price = widget.country.credits;
  bool _busy = false;
  String? _error;
  String? _priceNote;
  bool _tooMany = false;

  Future<void> _signIn() async {
    final nav = Navigator.of(context);
    await nav.push<bool>(MaterialPageRoute(
      builder: (ctx) => SignInScreen(
        onDone: () => Navigator.of(ctx).pop(true),
        onRegister: () => Navigator.of(ctx).pushReplacement(MaterialPageRoute(
          // New accounts enter the emailed code right away, then come back to the sheet.
          builder: (c2) => RegisterScreen(
            onDone: () => Navigator.of(c2).pushReplacement(MaterialPageRoute(
              builder: (c3) => VerifyEmailScreen(onDone: () => Navigator.of(c3).pop(true)),
            )),
          ),
        )),
        onForgot: () => Navigator.of(ctx).push(MaterialPageRoute(
          builder: (c3) => ForgotPasswordScreen(onDone: () => Navigator.of(c3).pop()),
        )),
      ),
    ));
  }

  void _leaveTo(String location) {
    final router = GoRouter.of(context);
    Navigator.of(context).pop();
    router.go(location);
  }

  Future<void> _buy() async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
      _tooMany = false;
    });
    final router = GoRouter.of(context);
    final nav = Navigator.of(context);
    try {
      final o = await ref.read(apiProvider).buy(
            service: widget.service.slug,
            country: widget.country.slug,
            credits: _price,
            idempotencyKey: _key,
          );
      ref.read(sessionProvider.notifier).refreshMe().ignore();
      nav.pop();
      router.push('/order/${o.id}');
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        switch (e.code) {
          case 'price_changed':
            final now = (e.extra['current_credits'] as num?)?.toInt();
            if (now != null) {
              _price = now;
              _priceNote = 'The price is now ${formatCredits(now)}.';
            } else {
              _error = e.message;
            }
          case 'insufficient_credits':
            ref.read(sessionProvider.notifier).refreshMe().ignore();
            _error = e.message;
          case 'too_many_active':
            _tooMany = true;
            _error = e.message;
          default:
            _error = e.message;
        }
      });
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(sessionProvider);
    final me = session.me;
    final short = me == null ? 0 : _price - me.balance;

    Widget action;
    if (!session.signedIn || me == null) {
      action = Pressable(child: FilledButton(onPressed: _signIn, child: const Text('Sign in to buy')));
    } else if (short > 0) {
      action = Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Text('You need ${formatCredits(short).replaceFirst(' vCredit', ' more vCredit')}',
            style: ui(14, color: VesmoColors.warning), textAlign: TextAlign.center),
        const SizedBox(height: 10),
        Pressable(child: FilledButton(onPressed: () => _leaveTo('/wallet'), child: const Text('Top up'))),
      ]);
    } else {
      action = Pressable(child: FilledButton(onPressed: _busy ? null : _buy, child: Text(_busy ? 'Buying…' : 'Buy for ${formatCredits(_price)}')));
    }

    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.stretch, children: [
          Text('${widget.service.name} in ${widget.country.name}', style: ui(20, weight: 500)),
          const SizedBox(height: 16),
          Row(children: [
            const VCoin(size: 26),
            const SizedBox(width: 8),
            Text(groupDigits(_price), style: ui(36, weight: 400)),
            const SizedBox(width: 8),
            Text(_price == 1 ? 'vCredit' : 'vCredits', style: ui(17, color: VesmoColors.faint)),
            const Spacer(),
            if (me != null) Text('You have ${formatCredits(me.balance)}', style: ui(12, color: VesmoColors.muted)),
          ]),
          const SizedBox(height: 12),
          Text('If no code arrives in time, your vCredits come back automatically.', style: ui(13, color: VesmoColors.muted)),
          const SizedBox(height: 18),
          if (_priceNote != null) Padding(padding: const EdgeInsets.only(bottom: 10), child: Text(_priceNote!, style: ui(14, color: VesmoColors.warning))),
          if (_error != null) Padding(padding: const EdgeInsets.only(bottom: 10), child: Text(_error!, style: ui(14, color: VesmoColors.danger))),
          if (_tooMany) Pressable(child: TextButton(onPressed: () => _leaveTo('/orders'), child: const Text('See my numbers'))),
          action,
        ]),
      ),
    );
  }
}
