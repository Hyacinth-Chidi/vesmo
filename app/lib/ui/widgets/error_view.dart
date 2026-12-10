import 'package:material_ui/material_ui.dart';

import '../theme.dart';
import 'form_bits.dart';

/// An error message with a "Try again" button.
class ErrorView extends StatelessWidget {
  const ErrorView({super.key, required this.error, required this.onRetry});
  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 24, horizontal: 20),
      child: Column(
        children: [
          Text(errorText(error), textAlign: TextAlign.center, style: ui(14, color: VesmoColors.muted)),
          const SizedBox(height: 12),
          OutlinedButton(onPressed: onRetry, style: OutlinedButton.styleFrom(minimumSize: const Size(140, 44)), child: const Text('Try again')),
        ],
      ),
    );
  }
}

/// A dark rounded panel, as in the reference design.
class Panel extends StatelessWidget {
  const Panel({super.key, required this.child, this.padding = EdgeInsets.zero});
  final Widget child;
  final EdgeInsets padding;
  @override
  Widget build(BuildContext context) => Container(
        clipBehavior: Clip.antiAlias,
        decoration: BoxDecoration(
          color: VesmoColors.panel,
          borderRadius: BorderRadius.circular(18),
          border: Border.all(color: VesmoColors.line),
        ),
        // Its own transparent Material, so tap ripples inside show above the panel colour.
        child: Material(type: MaterialType.transparency, child: Padding(padding: padding, child: child)),
      );
}
