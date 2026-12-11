import 'dart:async';

import 'package:vesmo/api/vesmo_api.dart';

/// In-memory VesmoApi for widget tests: script data and errors, read the call log.
class FakeVesmoApi implements VesmoApi {
  final List<String> calls = [];
  void Function() _onSignedOut = () {};

  // Scripted data.
  List<Service> services_ = [];
  List<Service> popular_ = [];
  Map<String, List<Country>> countriesBySlug = {};
  Me? me_;
  List<Order> orders_ = [];
  Map<String, List<Order>> orderReplies = {}; // successive replies for order(id)
  List<LedgerEntry> ledger_ = [];
  List<Pack> packs_ = [];
  Map<String, Logo> logos_ = {};
  List<SupportThread> supportThreads_ = [];
  Map<String, SupportThread> supportThreadById = {};
  Payment? started;
  List<Payment> checkReplies = [];

  /// Errors to throw, per method name, consumed in order.
  final Map<String, List<Object>> errors = {};

  /// When set, buy() waits on this before answering.
  Completer<void>? buyGate;
  Order? buyResult;
  bool _signedIn = false;

  void signIn(Me me) {
    me_ = me;
    _signedIn = true;
  }

  @override
  set onSignedOut(void Function() cb) => _onSignedOut = cb;
  void fireSignedOut() {
    _signedIn = false;
    _onSignedOut();
  }

  @override
  bool get signedIn => _signedIn;

  Future<T> _do<T>(String name, T Function() result) async {
    calls.add(name);
    final q = errors[name.split('(').first];
    if (q != null && q.isNotEmpty) throw q.removeAt(0);
    return result();
  }

  @override
  Future<void> restore(String refreshToken) => _do('restore($refreshToken)', () => _signedIn = true);

  @override
  Future<List<Service>> services({String q = '', bool popular = false, int limit = 200}) =>
      _do('services(q: $q, popular: $popular)', () {
        if (popular) return popular_.isEmpty ? services_.where((s) => s.popular).toList() : popular_;
        return services_.where((s) => q.isEmpty || s.name.toLowerCase().contains(q.toLowerCase())).toList();
      });

  @override
  Future<List<Country>> countries(String service, {String sort = 'success', String q = ''}) =>
      _do('countries($service, sort: $sort, q: $q)', () => countriesBySlug[service] ?? []);

  Tokens _tokens() => Tokens(access: 'a', accessExpiresAt: DateTime.now().add(const Duration(minutes: 15)), refresh: 'r');

  @override
  Future<Tokens> register(String email, String password, String name) => _do('register($email)', () {
        _signedIn = true;
        me_ ??= Me(id: 'u1', email: email, name: name, emailVerified: false, balance: 0);
        return _tokens();
      });

  @override
  Future<Tokens> login(String email, String password) => _do('login($email, $password)', () {
        _signedIn = true;
        me_ ??= Me(id: 'u1', email: email, name: '', emailVerified: true, balance: 0);
        return _tokens();
      });

  @override
  Future<void> logout() => _do('logout', () => _signedIn = false);

  @override
  Future<void> deleteAccount(String password) => _do('deleteAccount($password)', () => _signedIn = false);
  @override
  Future<void> forgotPassword(String email) => _do('forgotPassword($email)', () {});
  @override
  Future<void> resetPassword(String email, String code, String newPassword) => _do('resetPassword($email, $code)', () {});
  @override
  Future<void> verifyEmail(String code) => _do('verifyEmail($code)', () {});
  @override
  Future<void> resendVerification() => _do('resendVerification', () {});

  @override
  Future<Me> me() => _do('me', () => me_!);
  @override
  Future<List<LedgerEntry>> ledger({int before = 0}) => _do('ledger', () => ledger_);

  @override
  Future<Order> buy({required String service, required String country, required int credits, required String idempotencyKey}) async {
    calls.add('buy($service, $country, $credits, $idempotencyKey)');
    if (buyGate != null) await buyGate!.future;
    final q = errors['buy'];
    if (q != null && q.isNotEmpty) throw q.removeAt(0);
    return buyResult!;
  }

  @override
  Future<List<Order>> orders({bool activeOnly = false}) =>
      _do('orders(activeOnly: $activeOnly)', () => activeOnly ? orders_.where((o) => o.isActive).toList() : orders_);

  @override
  Future<Order> order(String id) => _do('order($id)', () {
        final replies = orderReplies[id];
        if (replies != null && replies.isNotEmpty) return replies.length > 1 ? replies.removeAt(0) : replies.first;
        return orders_.firstWhere((o) => o.id == id);
      });

  Order? actionResult;
  @override
  Future<Order> cancel(String id) => _do('cancel($id)', () => actionResult!);
  @override
  Future<Order> reportUsed(String id) => _do('reportUsed($id)', () => actionResult!);
  @override
  Future<Order> done(String id) => _do('done($id)', () => actionResult!);
  @override
  Future<void> reportProblem(String id, String note) => _do('reportProblem($id, $note)', () {});

  @override
  Future<List<SupportThread>> supportThreads() => _do('supportThreads', () => supportThreads_);

  @override
  Future<SupportThread> createSupportThread(String topic, String? orderId, String body) =>
      _do('createSupportThread($topic, $orderId, $body)', () => testThread(id: 't-new', topic: topic, messages: [testSupportMessage(body)]));

  @override
  Future<SupportThread> supportThread(String id) =>
      _do('supportThread($id)', () => supportThreadById[id] ?? supportThreads_.firstWhere((t) => t.id == id));

  @override
  Future<SupportMessage> sendSupportMessage(String id, String body) =>
      _do('sendSupportMessage($id, $body)', () => SupportMessage(id: 99, author: 'customer', body: body, at: DateTime(2026, 12, 11, 12, 5)));

  @override
  Future<Logo?> logo(String slug) => _do('logo($slug)', () => logos_[slug]);

  @override
  Future<List<Pack>> packs() => _do('packs', () => packs_);
  @override
  Future<Payment> startKorapay(int packId) => _do('startKorapay($packId)', () => started!);
  @override
  Future<Payment> payment(String id) => _do('payment($id)', () => started!);
  @override
  Future<Payment> checkPayment(String id) =>
      _do('checkPayment($id)', () => checkReplies.length > 1 ? checkReplies.removeAt(0) : checkReplies.first);
}

/// Test data helpers.
Order testOrder({
  String id = 'o1', String status = 'ACTIVE', String service = 'whatsapp', String country = 'england',
  int credits = 302, DateTime? expiresAt, bool canCancel = true, List<Sms> sms = const [], DateTime? createdAt,
}) =>
    Order(
      id: id, service: service, country: country, credits: credits, status: status, phone: '+447700900461',
      expiresAt: expiresAt, createdAt: createdAt ?? DateTime(2026, 12, 10, 12), needsReview: false,
      canCancel: canCancel, sms: sms,
    );

Sms testSms(String code, {String text = 'Your WhatsApp code: 482-913. Don\'t share this code with others.'}) =>
    Sms(sender: 'WhatsApp', text: text, code: code, receivedAt: DateTime(2026, 12, 10, 12, 2));

SupportMessage testSupportMessage(String body, {String author = 'customer', int id = 1}) =>
    SupportMessage(id: id, author: author, body: body, at: DateTime(2026, 12, 11, 10, 44));

SupportThread testThread({
  String id = 't1', String topic = 'number', String status = 'open', bool unread = false,
  SupportOrderRef? order, List<SupportMessage> messages = const [], SupportMessage? last,
}) =>
    SupportThread(
      id: id, topic: topic, status: status, unread: unread, order: order, messages: messages,
      lastMessage: last ?? (messages.isEmpty ? null : messages.last),
      createdAt: DateTime(2026, 12, 11, 10, 44), updatedAt: DateTime(2026, 12, 11, 11, 38),
    );

