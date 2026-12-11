import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../state/providers.dart';
import '../theme.dart';
import '../widgets/form_bits.dart';

class VerifyEmailScreen extends ConsumerStatefulWidget {
  const VerifyEmailScreen({super.key, required this.onDone});
  final VoidCallback onDone;

  @override
  ConsumerState<VerifyEmailScreen> createState() => _VerifyEmailScreenState();
}

class _VerifyEmailScreenState extends ConsumerState<VerifyEmailScreen> {
  final _code = TextEditingController();
  bool _busy = false;
  String? _error;
  String? _info;

  Future<void> _verify() async {
    setState(() {
      _busy = true;
      _error = null;
      _info = null;
    });
    try {
      await ref.read(apiProvider).verifyEmail(_code.text);
      await ref.read(sessionProvider.notifier).refreshMe();
      if (mounted) widget.onDone();
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _resend() async {
    setState(() {
      _error = null;
      _info = null;
    });
    try {
      await ref.read(apiProvider).resendVerification();
      if (mounted) setState(() => _info = 'A new code is on its way.');
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    }
  }

  @override
  Widget build(BuildContext context) {
    final email = ref.watch(sessionProvider).me?.email ?? 'your email';
    return AuthPage(
      title: 'Verify your email',
      intro: 'Enter the 6-digit code we sent to $email',
      children: [
        TextField(
          controller: _code,
          keyboardType: TextInputType.number,
          inputFormatters: digitsOnly6,
          autofillHints: const [AutofillHints.oneTimeCode],
          style: codeStyle(size: 26),
          textAlign: TextAlign.center,
          decoration: const InputDecoration(hintText: '000000'),
        ),
        const SizedBox(height: 14),
        ErrorLine(_error),
        if (_info != null) Padding(padding: const EdgeInsets.only(bottom: 12), child: Text(_info!, style: ui(13, color: VesmoColors.success))),
        Pressable(child: FilledButton(onPressed: _busy ? null : _verify, child: Text(_busy ? 'Checking…' : 'Verify'))),
        Pressable(child: TextButton(onPressed: _resend, child: const Text('Send a new code'))),
      ],
    );
  }
}
