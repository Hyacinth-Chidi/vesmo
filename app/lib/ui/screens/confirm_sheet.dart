import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../theme.dart';

/// Opens the buy sheet for one service in one country.
Future<void> showConfirmSheet(BuildContext context, {required Service service, required Country country}) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      builder: (_) => ConfirmSheet(service: service, country: country),
    );

class ConfirmSheet extends ConsumerStatefulWidget {
  const ConfirmSheet({super.key, required this.service, required this.country});
  final Service service;
  final Country country;
  @override
  ConsumerState<ConfirmSheet> createState() => _ConfirmSheetState();
}

class _ConfirmSheetState extends ConsumerState<ConfirmSheet> {
  @override
  Widget build(BuildContext context) {
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
        child: Column(mainAxisSize: MainAxisSize.min, crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text('${widget.service.name} in ${widget.country.name}', style: ui(20, weight: 500)),
          const SizedBox(height: 6),
          Text(formatCredits(widget.country.credits), style: ui(15, color: VesmoColors.muted)),
        ]),
      ),
    );
  }
}
