import 'models.dart';

export 'models.dart';

/// An error from the Vesmo API. status 0 means the request never got an answer.
class ApiException implements Exception {
  ApiException(this.status, this.code, this.message, [Map<String, dynamic>? extra]) : extra = extra ?? const {};
  final int status;
  final String code;
  final String message;
  final Map<String, dynamic> extra;

  static ApiException network() => ApiException(0, 'network', "Can't reach Vesmo. Check your connection and try again.");

  @override
  String toString() => 'ApiException($status $code: $message)';
}

/// Everything the app asks of the backend.
abstract class VesmoApi {
  /// Called when the session ends because the refresh token was refused.
  set onSignedOut(void Function() cb);

  bool get signedIn;

  Future<void> restore(String refreshToken);

  Future<List<Service>> services({String q = '', bool popular = false, int limit = 200});
  Future<List<Country>> countries(String service, {String sort = 'success', String q = ''});

  Future<Tokens> register(String email, String password, String name);
  Future<Tokens> login(String email, String password);
  Future<void> logout();

  /// Deletes the signed-in account (confirmed with its password) and signs out locally.
  Future<void> deleteAccount(String password);
  Future<void> forgotPassword(String email);
  Future<void> resetPassword(String email, String code, String newPassword);
  Future<void> verifyEmail(String code);
  Future<void> resendVerification();

  Future<Me> me();
  Future<List<LedgerEntry>> ledger({int before = 0});

  Future<Order> buy({required String service, required String country, required int credits, required String idempotencyKey});
  Future<List<Order>> orders({bool activeOnly = false});
  Future<Order> order(String id);
  Future<Order> cancel(String id);
  Future<Order> reportUsed(String id);
  Future<Order> done(String id);
  Future<void> reportProblem(String id, String note);

  /// The app's logo tile, or null when it has none.
  Future<Logo?> logo(String slug);
  Future<List<SupportThread>> supportThreads();
  Future<SupportThread> createSupportThread(String topic, String? orderId, String body);
  Future<SupportThread> supportThread(String id);
  Future<SupportMessage> sendSupportMessage(String id, String body);
  Future<List<Pack>> packs();
  Future<Payment> startKorapay(int packId);
  Future<Payment> payment(String id);
  Future<Payment> checkPayment(String id);
}
