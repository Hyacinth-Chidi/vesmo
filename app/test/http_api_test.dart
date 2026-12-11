import 'dart:convert';
import 'dart:io' show SocketException;

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:vesmo/api/http_api.dart';
import 'package:vesmo/api/vesmo_api.dart';

http.Response json(Object body, [int status = 200]) =>
    http.Response(jsonEncode(body), status, headers: {'content-type': 'application/json'});

Map<String, dynamic> tokens(String a, String r) => {
      'access_token': a,
      'access_expires_at': '2026-12-10T12:15:00Z',
      'refresh_token': r,
    };

Map<String, dynamic> orderJson(String id) => {
      'id': id, 'service': 'whatsapp', 'country': 'usa', 'credits': 302, 'status': 'ACTIVE',
      'phone': '+15550001234', 'expires_at': '2026-12-10T12:20:00Z', 'created_at': '2026-12-10T12:00:00Z',
      'needs_review': false, 'can_cancel': true, 'sms': <Object>[],
    };

void main() {
  test('parsesServicesAndCountries', () async {
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/catalog/services') {
        expect(req.url.queryParameters['q'], 'whats');
        return json({'services': [
          {'slug': 'whatsapp', 'name': 'WhatsApp', 'from_credits': 99, 'in_stock': true, 'country_count': 38, 'popular': true},
          {'slug': 'x', 'name': 'X', 'from_credits': null, 'in_stock': false, 'country_count': 0, 'popular': false},
        ]});
      }
      return json({'countries': [
        {'slug': 'usa', 'name': 'USA', 'iso': 'us', 'prefix': '+1', 'credits': 302, 'success_rate': 82.4, 'in_stock': true},
        {'slug': 'england', 'name': 'England', 'iso': 'gb', 'prefix': '+44', 'credits': 400, 'success_rate': null, 'in_stock': false},
      ]});
    }), 'http://api.test', saveRefresh: (_) async {});
    final s = await api.services(q: 'whats');
    expect(s.first.name, 'WhatsApp');
    expect(s.first.fromCredits, 99);
    expect(s[1].fromCredits, isNull);
    final c = await api.countries('whatsapp', sort: 'price');
    expect(c.first.successRate, 82.4);
    expect(c[1].successRate, isNull);
    expect(c[1].inStock, isFalse);
  });

  test('mapsApiErrors', () async {
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/login') return json(tokens('a1', 'r1'));
      if (req.url.path == '/v1/orders' && req.method == 'POST') {
        return json({'error': {'code': 'price_changed', 'message': 'The price has changed.', 'current_credits': 320}}, 409);
      }
      throw const SocketException('down');
    }), 'http://api.test', saveRefresh: (_) async {});
    await api.login('a@x.com', 'password123');
    final e = await api.buy(service: 'whatsapp', country: 'usa', credits: 302, idempotencyKey: 'k1').then<Object>((_) => 'ok', onError: (Object e) => e);
    expect(e, isA<ApiException>());
    e as ApiException;
    expect(e.status, 409);
    expect(e.code, 'price_changed');
    expect(e.extra['current_credits'], 320);
    final n = await api.me().then<Object>((_) => 'ok', onError: (Object e) => e) as ApiException;
    expect(n.status, 0);
    expect(n.code, 'network');
    expect(n.message, "Can't reach Vesmo. Check your connection and try again.");
  });

  test('refreshesOnceThenRetries', () async {
    var ordersCalls = 0, refreshCalls = 0;
    final saved = <String?>[];
    final seenAuth = <String?>[];
    final api = HttpVesmoApi(MockClient((req) async {
      switch (req.url.path) {
        case '/v1/auth/login':
          return json(tokens('a1', 'r1'));
        case '/v1/auth/refresh':
          refreshCalls++;
          expect(jsonDecode(req.body), {'refresh_token': 'r1'});
          return json(tokens('a2', 'r2'));
        case '/v1/orders':
          ordersCalls++;
          seenAuth.add(req.headers['authorization']);
          if (ordersCalls == 1) return json({'error': {'code': 'unauthorized', 'message': 'Please sign in again.'}}, 401);
          return json({'orders': [orderJson('o1')]});
      }
      return json({}, 404);
    }), 'http://api.test', saveRefresh: (r) async => saved.add(r));
    await api.login('a@x.com', 'password123');
    final list = await api.orders();
    expect(list.single.id, 'o1');
    expect(refreshCalls, 1);
    expect(seenAuth, ['Bearer a1', 'Bearer a2']);
    expect(saved.last, 'r2');
  });

  test('parallelCallsShareOneRefresh', () async {
    var refreshCalls = 0;
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/login') return json(tokens('a1', 'r1'));
      if (req.url.path == '/v1/auth/refresh') {
        refreshCalls++;
        await Future<void>.delayed(const Duration(milliseconds: 20));
        return json(tokens('a2', 'r2'));
      }
      if (req.headers['authorization'] == 'Bearer a1') return json({'error': {'code': 'unauthorized', 'message': 'x'}}, 401);
      return json({'id': 'u1', 'email': 'a@x.com', 'name': 'A', 'email_verified': true, 'balance': 5});
    }), 'http://api.test', saveRefresh: (_) async {});
    await api.login('a@x.com', 'password123');
    final both = await Future.wait([api.me(), api.me()]);
    expect(both.map((m) => m.balance), [5, 5]);
    expect(refreshCalls, 1);
  });

  test('refreshFailureSignsOut', () async {
    final saved = <String?>[];
    var signedOut = 0;
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/login') return json(tokens('a1', 'r1'));
      return json({'error': {'code': 'unauthorized', 'message': 'Please sign in again.'}}, 401);
    }), 'http://api.test', saveRefresh: (r) async => saved.add(r));
    api.onSignedOut = () => signedOut++;
    await api.login('a@x.com', 'password123');
    final e = await api.me().then<Object>((_) => 'ok', onError: (Object e) => e) as ApiException;
    expect(e.code, 'signed_out');
    expect(saved.last, isNull);
    expect(signedOut, 1);
  });

  test('buySendsExactBody', () async {
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/login') return json(tokens('a1', 'r1'));
      expect(req.method, 'POST');
      expect(jsonDecode(req.body), {'service': 'whatsapp', 'country': 'usa', 'credits': 302, 'idempotency_key': 'k1'});
      return json(orderJson('o9'), 201);
    }), 'http://api.test', saveRefresh: (_) async {});
    await api.login('a@x.com', 'password123');
    final o = await api.buy(service: 'whatsapp', country: 'usa', credits: 302, idempotencyKey: 'k1');
    expect(o.id, 'o9');
    expect(o.isActive, isTrue);
    expect(o.expiresAt, DateTime.utc(2026, 12, 10, 12, 20));
  });

  test('restore exchanges a stored refresh token', () async {
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/refresh') return json(tokens('a5', 'r5'));
      expect(req.headers['authorization'], 'Bearer a5');
      return json({'id': 'u1', 'email': 'a@x.com', 'name': 'A', 'email_verified': false, 'balance': 1240});
    }), 'http://api.test', saveRefresh: (_) async {});
    await api.restore('r4');
    expect((await api.me()).balance, 1240);
  });

  test('logoReturnsSvgPngOrNull', () async {
    final api = HttpVesmoApi(MockClient((req) async {
      switch (req.url.path) {
        case '/v1/logos/whatsapp':
          return http.Response('<svg/>', 200, headers: {'content-type': 'image/svg+xml'});
        case '/v1/logos/telegram':
          return http.Response.bytes([0x89, 0x50, 0x4e, 0x47], 200, headers: {'content-type': 'image/png'});
        default:
          return json({'error': {'code': 'no_logo', 'message': 'No logo for this app.'}}, 404);
      }
    }), 'https://api.test', saveRefresh: (_) async {});
    final wa = await api.logo('whatsapp');
    expect(wa!.isSvg, isTrue);
    expect(utf8.decode(wa.bytes), '<svg/>');
    final tg = await api.logo('telegram');
    expect(tg!.isSvg, isFalse);
    expect(tg.bytes, [0x89, 0x50, 0x4e, 0x47]);
    expect(await api.logo('nope'), isNull);
  });

  test('deleteAccountSendsPasswordAndSignsOutLocally', () async {
    final saved = <String?>[];
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/login') return json(tokens('a1', 'r1'));
      if (req.url.path == '/v1/me/delete') {
        expect(req.headers['Authorization'], 'Bearer a1');
        expect(jsonDecode(req.body), {'password': 'password123'});
        return json({'deleted': true});
      }
      return json({}, 404);
    }), 'https://api.test', saveRefresh: (r) async => saved.add(r));
    await api.login('a@x.com', 'password123');
    await api.deleteAccount('password123');
    expect(api.signedIn, isFalse);
    expect(saved.last, isNull);
  });

  test('parsesSupportThreads', () async {
    final api = HttpVesmoApi(MockClient((req) async {
      if (req.url.path == '/v1/auth/login') return json(tokens('a1', 'r1'));
      if (req.url.path == '/v1/support/threads' && req.method == 'GET') {
        return json({'threads': [
          {'id': 't1', 'topic': 'payment', 'status': 'answered', 'unread': true,
           'order': {'id': 'o1', 'service': 'whatsapp', 'country': 'usa', 'status': 'COMPLETED'},
           'last_message': {'id': 3, 'author': 'support', 'body': 'Done', 'at': '2026-12-11T11:38:00Z'},
           'created_at': '2026-12-11T10:44:00Z', 'updated_at': '2026-12-11T11:38:00Z'},
        ]});
      }
      if (req.url.path == '/v1/support/threads' && req.method == 'POST') {
        expect(jsonDecode(req.body), {'topic': 'number', 'order_id': 'o1', 'body': 'Hi'});
        return json({'id': 't9', 'topic': 'number', 'status': 'open', 'unread': false, 'order': null,
          'messages': [{'id': 1, 'author': 'customer', 'body': 'Hi', 'at': '2026-12-11T10:44:00Z'}],
          'created_at': '2026-12-11T10:44:00Z', 'updated_at': '2026-12-11T10:44:00Z'}, 201);
      }
      return json({}, 404);
    }), 'https://api.test', saveRefresh: (_) async {});
    await api.login('a@x.com', 'password123');
    final list = await api.supportThreads();
    expect(list.single.unread, isTrue);
    expect(list.single.order!.service, 'whatsapp');
    expect(list.single.lastMessage!.fromSupport, isTrue);
    final t = await api.createSupportThread('number', 'o1', 'Hi');
    expect(t.id, 't9');
    expect(t.messages.single.body, 'Hi');
  });
}
