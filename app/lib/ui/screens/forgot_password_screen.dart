import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../state/providers.dart';
import '../widgets/form_bits.dart';

class ForgotPasswordScreen extends ConsumerStatefulWidget {
  const ForgotPasswordScreen({super.key, required this.onDone});
  final VoidCallback onDone;

  @override
  ConsumerState<ForgotPasswordScreen> createState() => _ForgotPasswordScreenState();
}

class _ForgotPasswordScreenState extends ConsumerState<ForgotPasswordScreen> {
  final _email = TextEditingController();
  final _code = TextEditingController();
  final _password = TextEditingController();
  bool _sent = false;
  bool _busy = false;
  String? _error;

  Future<void> _run(Future<void> Function() action) async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await action();
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final api = ref.read(apiProvider);
    if (!_sent) {
      return AuthPage(
        title: 'Reset your password',
        intro: "We'll email you a code if there's an account for this address.",
        children: [
          LabeledField(label: 'Email', controller: _email, keyboard: TextInputType.emailAddress),
          ErrorLine(_error),
          Pressable(child: FilledButton(
            onPressed: _busy ? null : () => _run(() async {
              await api.forgotPassword(_email.text.trim());
              if (mounted) setState(() => _sent = true);
            }),
            child: Text(_busy ? 'Sending…' : 'Send code'),
          )),
        ],
      );
    }
    return AuthPage(
      title: 'Choose a new password',
      intro: 'Enter the code we sent to ${_email.text.trim()} and your new password.',
      children: [
        LabeledField(label: '6-digit code', controller: _code, keyboard: TextInputType.number, formatters: digitsOnly6),
        LabeledField(label: 'New password', controller: _password, obscure: true, hint: '8 to 72 characters'),
        ErrorLine(_error),
        Pressable(child: FilledButton(
          onPressed: _busy ? null : () {
            final messenger = ScaffoldMessenger.of(context);
            _run(() async {
              await api.resetPassword(_email.text.trim(), _code.text, _password.text);
              messenger.showSnackBar(const SnackBar(content: Text('Password changed. Sign in with your new password.')));
              if (mounted) widget.onDone();
            });
          },
          child: Text(_busy ? 'Saving…' : 'Set new password'),
        )),
      ],
    );
  }
}
