import 'dart:typed_data';

// Data shapes of the Vesmo customer API (backend/internal/httpapi).

DateTime _t(Object? v) => DateTime.parse(v as String);
DateTime? _tn(Object? v) => v == null ? null : DateTime.parse(v as String);
int? _in(Object? v) => v == null ? null : (v as num).toInt();

class Tokens {
  Tokens({required this.access, required this.accessExpiresAt, required this.refresh});
  factory Tokens.fromJson(Map<String, dynamic> j) =>
      Tokens(access: j['access_token'] as String, accessExpiresAt: _t(j['access_expires_at']), refresh: j['refresh_token'] as String);
  final String access;
  final DateTime accessExpiresAt;
  final String refresh;
}

class Service {
  Service({required this.slug, required this.name, this.fromCredits, required this.inStock, required this.countryCount, required this.popular});
  factory Service.fromJson(Map<String, dynamic> j) => Service(
        slug: j['slug'] as String,
        name: j['name'] as String,
        fromCredits: _in(j['from_credits']),
        inStock: j['in_stock'] as bool? ?? false,
        countryCount: _in(j['country_count']) ?? 0,
        popular: j['popular'] as bool? ?? false,
      );
  final String slug, name;
  final int? fromCredits;
  final bool inStock;
  final int countryCount;
  final bool popular;
}

class Country {
  Country({required this.slug, required this.name, required this.iso, required this.prefix, required this.credits, this.successRate, required this.inStock});
  factory Country.fromJson(Map<String, dynamic> j) => Country(
        slug: j['slug'] as String,
        name: j['name'] as String,
        iso: j['iso'] as String? ?? '',
        prefix: j['prefix'] as String? ?? '',
        credits: (j['credits'] as num).toInt(),
        successRate: (j['success_rate'] as num?)?.toDouble(),
        inStock: j['in_stock'] as bool? ?? false,
      );
  final String slug, name, iso, prefix;
  final int credits;
  final double? successRate;
  final bool inStock;
}

class Sms {
  Sms({required this.sender, required this.text, required this.code, required this.receivedAt});
  factory Sms.fromJson(Map<String, dynamic> j) => Sms(
        sender: j['sender'] as String? ?? '',
        text: j['text'] as String? ?? '',
        code: j['code'] as String? ?? '',
        receivedAt: _t(j['received_at']),
      );
  final String sender, text, code;
  final DateTime receivedAt;
}

class Order {
  Order({
    required this.id, required this.service, required this.country, required this.credits, required this.status,
    required this.phone, this.expiresAt, required this.createdAt, required this.needsReview, required this.canCancel, required this.sms,
  });
  factory Order.fromJson(Map<String, dynamic> j) => Order(
        id: j['id'] as String,
        service: j['service'] as String,
        country: j['country'] as String,
        credits: (j['credits'] as num).toInt(),
        status: j['status'] as String,
        phone: j['phone'] as String? ?? '',
        expiresAt: _tn(j['expires_at']),
        createdAt: _t(j['created_at']),
        needsReview: j['needs_review'] as bool? ?? false,
        canCancel: j['can_cancel'] as bool? ?? false,
        sms: [for (final s in (j['sms'] as List? ?? const [])) Sms.fromJson(s as Map<String, dynamic>)],
      );
  final String id, service, country, status, phone;
  final int credits;
  final DateTime? expiresAt;
  final DateTime createdAt;
  final bool needsReview, canCancel;
  final List<Sms> sms;

  bool get isActive => status == 'ACTIVE';
  String? get firstCode => sms.map((s) => s.code).where((c) => c.isNotEmpty).firstOrNull;
}

class Me {
  Me({required this.id, required this.email, required this.name, required this.emailVerified, required this.balance, this.supportUnread = 0});
  factory Me.fromJson(Map<String, dynamic> j) => Me(
        id: j['id'] as String,
        email: j['email'] as String,
        name: j['name'] as String? ?? '',
        emailVerified: j['email_verified'] as bool? ?? false,
        balance: (j['balance'] as num).toInt(),
        supportUnread: (j['support_unread'] as num?)?.toInt() ?? 0,
      );
  final String id, email, name;
  final bool emailVerified;
  final int balance;
  /// Support conversations with a reply the customer hasn't seen.
  final int supportUnread;
}

class LedgerEntry {
  LedgerEntry({required this.id, required this.kind, required this.amount, required this.createdAt, this.orderId});
  factory LedgerEntry.fromJson(Map<String, dynamic> j) => LedgerEntry(
        id: (j['id'] as num).toInt(),
        kind: j['kind'] as String,
        amount: (j['amount'] as num).toInt(),
        createdAt: _t(j['created_at']),
        orderId: j['order_id'] as String?,
      );
  final int id;
  final String kind;
  final int amount;
  final DateTime createdAt;
  final String? orderId;
}

class Pack {
  Pack({required this.id, required this.name, required this.credits, required this.badge, required this.korapayKobo});
  factory Pack.fromJson(Map<String, dynamic> j) => Pack(
        id: (j['id'] as num).toInt(),
        name: j['name'] as String,
        credits: (j['credits'] as num).toInt(),
        badge: j['badge'] as String? ?? '',
        korapayKobo: (j['korapay_kobo'] as num).toInt(),
      );
  final int id;
  final String name;
  final int credits;
  final String badge;
  final int korapayKobo;
}

class Payment {
  Payment({required this.id, required this.reference, required this.provider, required this.status, this.creditsGranted, this.checkoutUrl, required this.createdAt});
  factory Payment.fromJson(Map<String, dynamic> j) => Payment(
        id: j['payment_id'] as String,
        reference: j['reference'] as String? ?? '',
        provider: j['provider'] as String? ?? '',
        status: j['status'] as String,
        creditsGranted: _in(j['credits_granted']),
        checkoutUrl: j['checkout_url'] as String?,
        createdAt: _t(j['created_at']),
      );
  final String id, reference, provider, status;
  final int? creditsGranted;
  final String? checkoutUrl;
  final DateTime createdAt;
}

/// An app logo from GET /v1/logos/{slug}: a ready-made square tile.
class Logo {
  Logo(this.bytes, {required this.isSvg});
  final Uint8List bytes;
  final bool isSvg;
}

class SupportMessage {
  SupportMessage({required this.id, required this.author, required this.body, required this.at});
  factory SupportMessage.fromJson(Map<String, dynamic> j) => SupportMessage(
        id: (j['id'] as num).toInt(),
        author: j['author'] as String,
        body: j['body'] as String,
        at: _t(j['at']),
      );
  final int id;
  final String author, body;
  final DateTime at;
  bool get fromSupport => author == 'support';
}

class SupportOrderRef {
  SupportOrderRef({required this.id, required this.service, required this.country, required this.status});
  factory SupportOrderRef.fromJson(Map<String, dynamic> j) => SupportOrderRef(
        id: j['id'] as String,
        service: j['service'] as String,
        country: j['country'] as String,
        status: j['status'] as String,
      );
  final String id, service, country, status;
}

/// A help-and-support conversation. `status`: open (waiting for support),
/// answered (support replied), closed.
class SupportThread {
  SupportThread({
    required this.id, required this.topic, required this.status, required this.unread, this.order,
    this.lastMessage, this.messages = const [], required this.createdAt, required this.updatedAt,
  });
  factory SupportThread.fromJson(Map<String, dynamic> j) => SupportThread(
        id: j['id'] as String,
        topic: j['topic'] as String,
        status: j['status'] as String,
        unread: j['unread'] as bool? ?? false,
        order: j['order'] == null ? null : SupportOrderRef.fromJson(j['order'] as Map<String, dynamic>),
        lastMessage: j['last_message'] == null ? null : SupportMessage.fromJson(j['last_message'] as Map<String, dynamic>),
        messages: [for (final m in (j['messages'] as List? ?? const [])) SupportMessage.fromJson(m as Map<String, dynamic>)],
        createdAt: _t(j['created_at']),
        updatedAt: _t(j['updated_at']),
      );
  final String id, topic, status;
  final bool unread;
  final SupportOrderRef? order;
  final SupportMessage? lastMessage;
  final List<SupportMessage> messages;
  final DateTime createdAt, updatedAt;
}

