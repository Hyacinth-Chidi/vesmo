import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/vesmo_api.dart';
import '../theme.dart';

/// Message for an error thrown by the API (or anything else).
String errorText(Object e) => e is ApiException ? e.message : 'Something went wrong. Please try again.';

/// A plain titled page for the sign-in flows.
class AuthPage extends StatelessWidget {
  const AuthPage({super.key, required this.title, this.intro, required this.children});
  final String title;
  final String? intro;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(20, 4, 20, 32),
          children: [
            Text(title, style: ui(28, weight: 500)),
            if (intro != null) Padding(padding: const EdgeInsets.only(top: 8), child: Text(intro!, style: ui(14, color: VesmoColors.muted))),
            const SizedBox(height: 24),
            ...children,
          ],
        ),
      ),
    );
  }
}

class LabeledField extends StatelessWidget {
  const LabeledField({super.key, required this.label, required this.controller, this.obscure = false, this.keyboard, this.hint, this.formatters, this.autofill});
  final String label;
  final TextEditingController controller;
  final bool obscure;
  final TextInputType? keyboard;
  final String? hint;
  final List<TextInputFormatter>? formatters;
  final Iterable<String>? autofill;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(bottom: 14),
      child: TextField(
        controller: controller,
        obscureText: obscure,
        keyboardType: keyboard,
        inputFormatters: formatters,
        autofillHints: autofill,
        style: ui(15),
        decoration: InputDecoration(labelText: label, helperText: hint, helperStyle: ui(12, color: VesmoColors.faint)),
      ),
    );
  }
}

class ErrorLine extends StatelessWidget {
  const ErrorLine(this.message, {super.key});
  final String? message;
  @override
  Widget build(BuildContext context) => message == null
      ? const SizedBox.shrink()
      : Padding(padding: const EdgeInsets.only(bottom: 12), child: Text(message!, style: ui(13, color: VesmoColors.danger)));
}

final digitsOnly6 = <TextInputFormatter>[FilteringTextInputFormatter.digitsOnly, LengthLimitingTextInputFormatter(6)];
