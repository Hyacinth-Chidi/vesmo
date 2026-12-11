import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';

import 'fake_api.dart';
import 'test_app.dart';

Future<GoRouter> openSignedIn(WidgetTester t, String location, {bool motion = false}) async {
  final a = FakeVesmoApi()..signIn(Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 0));
  final c = testContainer(a);
  await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
  final r = await pumpApp(t, c, location: location, motion: motion);
  await t.pump();
  await t.pump();
  return r;
}

void main() {
  testWidgets('ordersEmptyShowsArtAndGetANumber', (t) async {
    final r = await openSignedIn(t, '/orders');
    await t.pumpAndSettle();
    expect(find.text('No numbers yet'), findsOneWidget);
    expect(find.text('Numbers you get show up here, with their codes.'), findsOneWidget);
    await t.tap(find.text('Get a number'));
    await t.pumpAndSettle();
    expect(currentPath(r), '/');
  });

  testWidgets('walletHistoryEmpty', (t) async {
    await openSignedIn(t, '/wallet');
    await t.pumpAndSettle();
    expect(find.text('No payments yet'), findsOneWidget);
    expect(find.text('Top-ups, purchases and refunds show up here.'), findsOneWidget);
  });

  testWidgets('helpEmpty', (t) async {
    await openSignedIn(t, '/help');
    await t.pumpAndSettle();
    expect(find.text('No conversations yet'), findsOneWidget);
    expect(find.text('Ask about a number, a payment or your account. We reply right here.'), findsOneWidget);
  });

  testWidgets('artLoopsStopWhenMotionReduced', (t) async {
    await openSignedIn(t, '/orders');
    await t.pumpAndSettle(); // would time out if the floating art kept moving
    expect(find.text('No numbers yet'), findsOneWidget);
  });

  testWidgets('artFloatsWithMotionOn', (t) async {
    await openSignedIn(t, '/orders', motion: true);
    await t.pump(const Duration(seconds: 1));
    await t.pump(const Duration(seconds: 1));
    expect(find.text('No numbers yet'), findsOneWidget);
    expect(t.binding.hasScheduledFrame, isTrue, reason: 'the empty-screen art keeps floating');
    await t.pumpWidget(const SizedBox());
  });

  test('brandAssetsAreBundled', () async {
    TestWidgetsFlutterBinding.ensureInitialized();
    for (final b in ['whatsapp', 'telegram', 'google', 'tiktok']) {
      expect(await rootBundle.loadString('assets/brands/$b.svg'), contains('<path'));
    }
  });
}
