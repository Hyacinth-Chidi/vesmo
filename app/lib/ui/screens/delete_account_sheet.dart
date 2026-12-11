import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../state/providers.dart';
import '../motion/sheet.dart';
import '../theme.dart';
import '../widgets/form_bits.dart';
import '../widgets/v_coin.dart';

/// Opens the delete-account sheet from the Account tab.
Future<void> showDeleteAccountSheet(BuildContext context) =>
    showVesmoSheet<void>(context, builder: (_) => const DeleteAccountSheet());

/// Says what deleting the account means, then asks for the password. If a
/// number is still waiting for a code, asks to finish or cancel it first.
class DeleteAccountSheet extends ConsumerStatefulWidget {
  const DeleteAccountSheet({super.key});
  @override
  ConsumerState<DeleteAccountSheet> createState() => _DeleteAccountSheetState();
}

class _DeleteAccountSheetState extends ConsumerState<DeleteAccountSheet> {
  final _password = TextEditingController();
  bool? _hasActive;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _password.addListener(() => setState(() {}));
    ref.read(apiProvider).orders(activeOnly: true).then(
          (o) => mounted ? setState(() => _hasActive = o.isNotEmpty) : null,
          onError: (_) => mounted ? setState(() => _hasActive = false) : null,
        );
  }

  @override
  void dispose() {
    _password.dispose();
    super.dispose();
  }

  Future<void> _delete() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    final nav = Navigator.of(context);
    try {
      await ref.read(sessionProvider.notifier).deleteAccount(_password.text);
      nav.pop();
    } on ApiException catch (e) {
      if (!mounted) return;
      if (e.code == 'active_orders') {
        setState(() => _hasActive = true);
      } else {
        setState(() => _error = errorText(e));
      }
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _point(InlineSpan span) => Padding(
        padding: const EdgeInsets.only(bottom: 10),
        child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Container(
            width: 6,
            height: 6,
            margin: const EdgeInsets.only(top: 8, right: 10),
            decoration: const BoxDecoration(shape: BoxShape.circle, color: VesmoColors.faint),
          ),
          Expanded(child: Text.rich(span, style: ui(14, color: const Color(0xFFCFCFCF), height: 1.45))),
        ]),
      );

  @override
  Widget build(BuildContext context) {
    final balance = ref.watch(sessionProvider.select((s) => s.me?.balance ?? 0));
    final Widget body;
    if (_hasActive == null) {
      body = const Padding(padding: EdgeInsets.all(28), child: Center(child: CircularProgressIndicator()));
    } else if (_hasActive!) {
      body = Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: const Color(0xFF2E2210),
            borderRadius: BorderRadius.circular(14),
            border: Border.all(color: const Color(0xFF4D3A17)),
          ),
          child: Text(
            "You have a number waiting for a code. Finish or cancel it first, so your vCredits aren't left hanging.",
            style: ui(13.5, color: VesmoColors.warning, height: 1.45),
          ),
        ),
        const SizedBox(height: 16),
        Pressable(child: FilledButton(
          onPressed: () {
            final router = GoRouter.of(context);
            Navigator.of(context).pop();
            router.go('/orders');
          },
          child: const Text('See my numbers'),
        )),
        Pressable(child: TextButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Close'))),
      ]);
    } else {
      body = Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        _point(TextSpan(children: [
          const TextSpan(text: 'Your '),
          const WidgetSpan(alignment: PlaceholderAlignment.middle, child: VCoin(size: 15)),
          TextSpan(text: ' ${formatCredits(balance)}', style: ui(14, weight: 700, color: VesmoColors.text)),
          const TextSpan(text: " are lost. They can't be paid out."),
        ])),
        _point(const TextSpan(text: "Your name, email, password, and your numbers' messages and codes are erased.")),
        _point(const TextSpan(text: 'We keep payment records the law requires, without your name or email.')),
        const SizedBox(height: 6),
        Text('Enter your password to confirm', style: ui(12.5, color: VesmoColors.muted)),
        const SizedBox(height: 6),
        TextField(
          controller: _password,
          obscureText: true,
          autofillHints: const [AutofillHints.password],
          style: ui(15),
          decoration: const InputDecoration(hintText: 'Password'),
        ),
        const SizedBox(height: 10),
        ErrorLine(_error),
        Pressable(child: FilledButton(
          style: FilledButton.styleFrom(backgroundColor: const Color(0xFFE5484D), foregroundColor: Colors.white),
          onPressed: _busy || _password.text.isEmpty ? null : _delete,
          child: Text(_busy ? 'Deleting…' : 'Delete my account'),
        )),
        Pressable(child: TextButton(onPressed: _busy ? null : () => Navigator.of(context).pop(), child: const Text('Keep my account'))),
      ]);
    }
    return Padding(
      padding: EdgeInsets.fromLTRB(20, 4, 20, 20 + MediaQuery.viewInsetsOf(context).bottom),
      child: SingleChildScrollView(
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, mainAxisSize: MainAxisSize.min, children: [
          Text('Delete your account?', style: ui(20, weight: 600)),
          const SizedBox(height: 14),
          body,
        ]),
      ),
    );
  }
}
