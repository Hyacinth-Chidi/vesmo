import 'package:material_ui/material_ui.dart';

import '../../format.dart';
import '../art/coin_flow.dart';
import '../motion/pressable.dart';
import '../motion/sheet.dart';
import '../theme.dart';

/// Shown once a payment is confirmed: coins flow into the balance coin.
Future<void> showTopUpReceived(BuildContext context, int credits) => showVesmoSheet<void>(
      context,
      builder: (context) => Padding(
        padding: const EdgeInsets.fromLTRB(22, 0, 22, 18),
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          const SizedBox(height: 200, child: FittedBox(child: CoinFlowArt())),
          const SizedBox(height: 8),
          Text('Top-up received', style: ui(22, weight: 600), textAlign: TextAlign.center),
          const SizedBox(height: 6),
          Text('${formatSigned(credits)} is in your wallet.', style: ui(14, color: VesmoColors.muted), textAlign: TextAlign.center),
          const SizedBox(height: 22),
          Pressable(child: FilledButton(onPressed: () => Navigator.of(context).pop(), child: const Text('Done'))),
        ]),
      ),
    );
