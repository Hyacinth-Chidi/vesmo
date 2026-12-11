import 'package:material_ui/material_ui.dart';

import '../theme.dart';

/// An empty screen as an invitation: art, a title, one line, maybe a button.
class EmptyState extends StatelessWidget {
  const EmptyState({super.key, required this.art, required this.title, required this.body, this.action});
  final Widget art;
  final String title, body;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 300),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            ExcludeSemantics(child: art),
            const SizedBox(height: 10),
            Text(title, style: ui(19, weight: 600), textAlign: TextAlign.center),
            const SizedBox(height: 6),
            Text(body, style: ui(13.5, color: VesmoColors.muted, height: 1.5), textAlign: TextAlign.center),
            if (action != null) ...[const SizedBox(height: 18), SizedBox(width: 200, child: action)],
          ]),
        ),
      );
}
