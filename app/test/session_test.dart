import 'package:flutter_test/flutter_test.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';

import 'fake_api.dart';
import 'test_app.dart';

Me me({bool verified = true}) => Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: verified, balance: 1240);

void main() {
  test('restoresSessionFromStoredToken', () async {
    final api = FakeVesmoApi()..me_ = me();
    final c = testContainer(api, store: MemoryTokenStore('r1'));
    await c.read(sessionProvider.notifier).restore();
    final s = c.read(sessionProvider);
    expect(api.calls, containsAllInOrder(['restore(r1)', 'me']));
    expect(s.signedIn, isTrue);
    expect(s.me?.balance, 1240);
    expect(s.restoring, isFalse);
  });

  test('no stored token means guest', () async {
    final api = FakeVesmoApi();
    final c = testContainer(api);
    await c.read(sessionProvider.notifier).restore();
    expect(c.read(sessionProvider).signedIn, isFalse);
    expect(api.calls, isEmpty);
  });

  test('signOutClearsEverything', () async {
    final api = FakeVesmoApi()..signIn(me());
    final store = MemoryTokenStore('r1');
    final c = testContainer(api, store: store);
    await c.read(sessionProvider.notifier).signIn('a@x.com', 'password123');
    await c.read(sessionProvider.notifier).signOut();
    expect(api.calls, contains('logout'));
    expect(store.value, isNull);
    expect(c.read(sessionProvider).signedIn, isFalse);
  });

  test('signedOutNoticeShown', () async {
    final api = FakeVesmoApi()..signIn(me());
    final c = testContainer(api);
    await c.read(sessionProvider.notifier).signIn('a@x.com', 'password123');
    api.fireSignedOut();
    final s = c.read(sessionProvider);
    expect(s.signedIn, isFalse);
    expect(s.notice, 'You were signed out. Please sign in again.');
  });
}
