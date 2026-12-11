import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../state/providers.dart';
import '../widgets/form_bits.dart';

class SignInScreen extends ConsumerStatefulWidget {
  const SignInScreen({super.key, required this.onDone, this.onRegister, this.onForgot});
  final VoidCallback onDone;
  final VoidCallback? onRegister;
  final VoidCallback? onForgot;

  @override
  ConsumerState<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends ConsumerState<SignInScreen> {
  final _email = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;
  String? _error;

  Future<void> _submit() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(sessionProvider.notifier).signIn(_email.text.trim(), _password.text);
      if (mounted) widget.onDone();
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    return AuthPage(
      title: 'Sign in',
      intro: 'Sign in to buy numbers and top up vCredits.',
      children: [
        LabeledField(label: 'Email', controller: _email, keyboard: TextInputType.emailAddress, autofill: const [AutofillHints.email]),
        LabeledField(label: 'Password', controller: _password, obscure: true, autofill: const [AutofillHints.password]),
        ErrorLine(_error),
        Pressable(child: FilledButton(onPressed: _busy ? null : _submit, child: Text(_busy ? 'Signing in…' : 'Sign in'))),
        const SizedBox(height: 8),
        if (widget.onRegister != null) Pressable(child: TextButton(onPressed: widget.onRegister, child: const Text('Create an account'))),
        if (widget.onForgot != null) Pressable(child: TextButton(onPressed: widget.onForgot, child: const Text('Forgot password?'))),
      ],
    );
  }
}
