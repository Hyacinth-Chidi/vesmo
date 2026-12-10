import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import '../api/http_api.dart';
import '../api/vesmo_api.dart';
import '../config.dart';
import 'session.dart';

export 'payments.dart' show launcherProvider, pendingPaymentProvider, PendingPayment;
export 'session.dart' show SessionState, SessionController, TokenStore;

final tokenStoreProvider = Provider<TokenStore>((ref) => SecureTokenStore());

final apiProvider = Provider<VesmoApi>(
  (ref) => HttpVesmoApi(http.Client(), apiBase, saveRefresh: (r) => ref.read(tokenStoreProvider).write(r)),
);

final sessionProvider = NotifierProvider<SessionController, SessionState>(SessionController.new);

/// The clock, replaceable in tests.
final clockProvider = Provider<DateTime Function()>((ref) => DateTime.now);
