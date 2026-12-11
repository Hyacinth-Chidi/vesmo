import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import 'vesmo_api.dart';

/// VesmoApi over HTTP. The access token stays in memory; the refresh token is
/// handed to [saveRefresh] whenever it changes (null when signed out).
class HttpVesmoApi implements VesmoApi {
  HttpVesmoApi(this._client, String base, {required Future<void> Function(String? refresh) saveRefresh})
      : _base = base.replaceAll(RegExp(r'/+$'), ''),
        _saveRefresh = saveRefresh; // ignore: prefer_initializing_formals

  final http.Client _client;
  final String _base;
  final Future<void> Function(String?) _saveRefresh;
  String? _access;
  String? _refresh;
  Future<bool>? _refreshing;
  void Function() _onSignedOut = () {};

  @override
  set onSignedOut(void Function() cb) => _onSignedOut = cb;

  @override
  bool get signedIn => _refresh != null;

  Uri _uri(String path, [Map<String, String>? query]) =>
      Uri.parse('$_base$path').replace(queryParameters: (query == null || query.isEmpty) ? null : query);

  Future<http.Response> _send(String method, String path, {Map<String, String>? query, Object? body, bool auth = false}) async {
    final headers = <String, String>{'Accept': 'application/json'};
    if (body != null) headers['Content-Type'] = 'application/json';
    if (auth && _access != null) headers['Authorization'] = 'Bearer $_access';
    final req = http.Request(method, _uri(path, query))..headers.addAll(headers);
    if (body != null) req.body = jsonEncode(body);
    try {
      return await http.Response.fromStream(await _client.send(req).timeout(const Duration(seconds: 30)));
    } on ApiException {
      rethrow;
    } catch (_) {
      throw ApiException.network();
    }
  }

  ApiException _error(http.Response r) {
    try {
      final e = (jsonDecode(r.body) as Map<String, dynamic>)['error'] as Map<String, dynamic>;
      final extra = Map<String, dynamic>.of(e)..remove('code')..remove('message');
      return ApiException(r.statusCode, e['code'] as String? ?? 'error', e['message'] as String? ?? 'Something went wrong.', extra);
    } catch (_) {
      return ApiException(r.statusCode, 'error', 'Something went wrong (${r.statusCode}). Please try again.');
    }
  }

  /// One refresh at a time; parallel callers share it.
  Future<bool> _doRefresh() => _refreshing ??= () async {
        try {
          final token = _refresh;
          if (token == null) return false;
          final r = await _send('POST', '/v1/auth/refresh', body: {'refresh_token': token});
          if (r.statusCode != 200) return false;
          await _adopt(Tokens.fromJson(jsonDecode(r.body) as Map<String, dynamic>));
          return true;
        } on ApiException catch (e) {
          if (e.status == 0) rethrow;
          return false;
        } finally {
          _refreshing = null;
        }
      }();

  Future<void> _adopt(Tokens t) async {
    _access = t.access;
    _refresh = t.refresh;
    await _saveRefresh(t.refresh);
  }

  Future<void> _signOutLocally() async {
    _access = null;
    _refresh = null;
    await _saveRefresh(null);
  }

  /// Sends a request; for authed calls a 401 triggers one refresh and one retry.
  Future<dynamic> _call(String method, String path, {Map<String, String>? query, Object? body, bool auth = false}) async {
    final sentWith = _access;
    var r = await _send(method, path, query: query, body: body, auth: auth);
    if (auth && r.statusCode == 401) {
      // Another call may already have refreshed while this one was in flight.
      final refreshed = (_access != null && _access != sentWith) || await _doRefresh();
      if (!refreshed) {
        await _signOutLocally();
        _onSignedOut();
        throw ApiException(401, 'signed_out', 'Please sign in again.');
      }
      r = await _send(method, path, query: query, body: body, auth: auth);
    }
    if (r.statusCode >= 200 && r.statusCode < 300) {
      return r.body.isEmpty ? null : jsonDecode(r.body);
    }
    throw _error(r);
  }

  Map<String, dynamic> _obj(dynamic v) => v as Map<String, dynamic>;
  List<Map<String, dynamic>> _list(dynamic v, String key) => [for (final e in (_obj(v)[key] as List? ?? const [])) e as Map<String, dynamic>];

  @override
  Future<Logo?> logo(String slug) async {
    final r = await _send('GET', '/v1/logos/${Uri.encodeComponent(slug)}');
    if (r.statusCode == 404) return null;
    if (r.statusCode != 200) throw _error(r);
    return Logo(r.bodyBytes, isSvg: (r.headers['content-type'] ?? '').contains('svg'));
  }

  @override
  Future<void> restore(String refreshToken) async {
    _refresh = refreshToken;
    if (!await _doRefresh()) {
      await _signOutLocally();
      throw ApiException(401, 'signed_out', 'Please sign in again.');
    }
  }

  @override
  Future<List<Service>> services({String q = '', bool popular = false, int limit = 200}) async {
    final v = await _call('GET', '/v1/catalog/services', query: {
      if (q.isNotEmpty) 'q': q,
      if (popular) 'popular': '1',
      'limit': '$limit',
    });
    return _list(v, 'services').map(Service.fromJson).toList();
  }

  @override
  Future<List<Country>> countries(String service, {String sort = 'success', String q = ''}) async {
    final v = await _call('GET', '/v1/catalog/services/${Uri.encodeComponent(service)}/countries', query: {
      'sort': sort,
      if (q.isNotEmpty) 'q': q,
    });
    return _list(v, 'countries').map(Country.fromJson).toList();
  }

  Future<Tokens> _session(String path, Map<String, String> body) async {
    final t = Tokens.fromJson(_obj(await _call('POST', path, body: body)));
    await _adopt(t);
    return t;
  }

  @override
  Future<Tokens> register(String email, String password, String name) =>
      _session('/v1/auth/register', {'email': email, 'password': password, 'name': name});

  @override
  Future<Tokens> login(String email, String password) => _session('/v1/auth/login', {'email': email, 'password': password});

  @override
  Future<void> logout() async {
    final token = _refresh;
    await _signOutLocally();
    if (token != null) {
      try {
        await _send('POST', '/v1/auth/logout', body: {'refresh_token': token});
      } catch (_) {
        // signed out locally either way
      }
    }
  }

  @override
  Future<void> deleteAccount(String password) async {
    await _call('POST', '/v1/me/delete', body: {'password': password}, auth: true);
    await _signOutLocally();
  }

  @override
  Future<void> forgotPassword(String email) => _call('POST', '/v1/auth/forgot-password', body: {'email': email});

  @override
  Future<void> resetPassword(String email, String code, String newPassword) =>
      _call('POST', '/v1/auth/reset-password', body: {'email': email, 'code': code, 'password': newPassword});

  @override
  Future<void> verifyEmail(String code) => _call('POST', '/v1/auth/verify-email', body: {'code': code}, auth: true);

  @override
  Future<void> resendVerification() => _call('POST', '/v1/auth/verify-email/resend', auth: true);

  @override
  Future<Me> me() async => Me.fromJson(_obj(await _call('GET', '/v1/me', auth: true)));

  @override
  Future<List<LedgerEntry>> ledger({int before = 0}) async {
    final v = await _call('GET', '/v1/me/ledger', query: {if (before > 0) 'before': '$before'}, auth: true);
    return _list(v, 'entries').map(LedgerEntry.fromJson).toList();
  }

  @override
  Future<Order> buy({required String service, required String country, required int credits, required String idempotencyKey}) async =>
      Order.fromJson(_obj(await _call('POST', '/v1/orders', auth: true, body: {
        'service': service,
        'country': country,
        'credits': credits,
        'idempotency_key': idempotencyKey,
      })));

  @override
  Future<List<Order>> orders({bool activeOnly = false}) async {
    final v = await _call('GET', '/v1/orders', query: {if (activeOnly) 'active': '1', 'limit': '50'}, auth: true);
    return _list(v, 'orders').map(Order.fromJson).toList();
  }

  Future<Order> _orderCall(String method, String path) async => Order.fromJson(_obj(await _call(method, path, auth: true)));

  @override
  Future<Order> order(String id) => _orderCall('GET', '/v1/orders/${Uri.encodeComponent(id)}');
  @override
  Future<Order> cancel(String id) => _orderCall('POST', '/v1/orders/${Uri.encodeComponent(id)}/cancel');
  @override
  Future<Order> reportUsed(String id) => _orderCall('POST', '/v1/orders/${Uri.encodeComponent(id)}/used');
  @override
  Future<Order> done(String id) => _orderCall('POST', '/v1/orders/${Uri.encodeComponent(id)}/done');

  @override
  Future<void> reportProblem(String id, String note) =>
      _call('POST', '/v1/orders/${Uri.encodeComponent(id)}/problem', body: {'note': note}, auth: true);

  @override
  Future<List<SupportThread>> supportThreads() async =>
      _list(await _call('GET', '/v1/support/threads', auth: true), 'threads').map(SupportThread.fromJson).toList();

  @override
  Future<SupportThread> createSupportThread(String topic, String? orderId, String body) async =>
      SupportThread.fromJson(_obj(await _call('POST', '/v1/support/threads',
          body: {'topic': topic, 'order_id': ?orderId, 'body': body}, auth: true)));

  @override
  Future<SupportThread> supportThread(String id) async =>
      SupportThread.fromJson(_obj(await _call('GET', '/v1/support/threads/${Uri.encodeComponent(id)}', auth: true)));

  @override
  Future<SupportMessage> sendSupportMessage(String id, String body) async => SupportMessage.fromJson(
      _obj(await _call('POST', '/v1/support/threads/${Uri.encodeComponent(id)}/messages', body: {'body': body}, auth: true)));

  @override
  Future<List<Pack>> packs() async => _list(await _call('GET', '/v1/packs'), 'packs').map(Pack.fromJson).toList();

  @override
  Future<Payment> startKorapay(int packId) async =>
      Payment.fromJson(_obj(await _call('POST', '/v1/payments/korapay', body: {'pack_id': packId}, auth: true)));

  @override
  Future<Payment> payment(String id) async => Payment.fromJson(_obj(await _call('GET', '/v1/payments/${Uri.encodeComponent(id)}', auth: true)));

  @override
  Future<Payment> checkPayment(String id) async =>
      Payment.fromJson(_obj(await _call('POST', '/v1/payments/${Uri.encodeComponent(id)}/check', auth: true)));
}
