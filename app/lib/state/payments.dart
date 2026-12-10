import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

import '../api/vesmo_api.dart';

/// Opens a URL outside the app (the Korapay checkout). Replaced in tests.
final launcherProvider = Provider<Future<bool> Function(Uri)>(
  (ref) => (uri) => launchUrl(uri, mode: LaunchMode.externalApplication),
);

/// A Korapay payment the customer started and we have not seen settle yet.
class PendingPayment extends Notifier<Payment?> {
  @override
  Payment? build() => null;
  void set(Payment p) => state = p;
  void clear() => state = null;
}

final pendingPaymentProvider = NotifierProvider<PendingPayment, Payment?>(PendingPayment.new);
