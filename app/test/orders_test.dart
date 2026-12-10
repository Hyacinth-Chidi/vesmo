import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';

import 'fake_api.dart';
import 'test_app.dart';

final t0 = DateTime(2026, 12, 10, 12, 0, 0);

Future<(FakeVesmoApi, dynamic)> openOrders(WidgetTester tester, List<Order> orders) async {
  tester.view.physicalSize = const Size(1236, 2745);
  tester.view.devicePixelRatio = 3;
  addTearDown(tester.view.reset);
  final a = FakeVesmoApi()
    ..signIn(Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 500))
    ..orders_ = orders;
  final c = testContainer(a, clock: () => t0);
  await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
  final router = await pumpApp(tester, c, location: '/orders');
  await tester.pump();
  await tester.pump();
  return (a, router);
}

void main() {
  testWidgets('guestPrompt', (tester) async {
    await pumpApp(tester, testContainer(FakeVesmoApi()), location: '/orders');
    await tester.pump();
    expect(find.text('Sign in to see your numbers'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
  });

  testWidgets('activeFirstThenHistory', (tester) async {
    await openOrders(tester, [
      testOrder(id: 'a1', service: 'telegram', expiresAt: t0.add(const Duration(minutes: 12, seconds: 5)), createdAt: t0),
      testOrder(id: 'h1', status: 'REFUNDED', canCancel: false, createdAt: t0.subtract(const Duration(hours: 1))),
      testOrder(id: 'h2', status: 'FAILED', canCancel: false, service: 'tiktok', createdAt: t0.subtract(const Duration(days: 1))),
    ]);
    final active = tester.getTopLeft(find.text('Active')).dy;
    final history = tester.getTopLeft(find.text('History')).dy;
    final telegram = tester.getTopLeft(find.text('Telegram')).dy;
    final refunded = tester.getTopLeft(find.text('Refunded')).dy;
    final failed = tester.getTopLeft(find.text('Failed')).dy;
    expect(active < telegram && telegram < history, isTrue, reason: 'active order sits under Active');
    expect(history < refunded && refunded < failed, isTrue, reason: 'history follows, newest first');
    expect(find.text('12:05'), findsOneWidget);
    expect(find.text('Waiting for code'), findsOneWidget);
    expect(find.text('+44 7700 900461'), findsNWidgets(3));
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('codeShownInHistory', (tester) async {
    await openOrders(tester, [
      testOrder(id: 'c1', status: 'COMPLETED', canCancel: false, sms: [testSms('482913')], createdAt: t0),
    ]);
    expect(find.text('482913'), findsOneWidget);
    expect(find.text('Code received'), findsOneWidget);
    expect(find.text('Today, 12:00'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('tapOpensOrder', (tester) async {
    final (_, router) = await openOrders(tester, [
      testOrder(id: 'c1', status: 'COMPLETED', canCancel: false, sms: [testSms('482913')], createdAt: t0),
    ]);
    await tester.tap(find.text('482913'));
    await tester.pump();
    await tester.pump();
    expect(currentPath(router), '/order/c1');
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('failedOrderWithoutNumberHasNoBlankLine', (tester) async {
    final o = testOrder(id: 'f1', status: 'FAILED', canCancel: false, createdAt: t0);
    await openOrders(tester, [
      Order(id: o.id, service: o.service, country: 'sierraleone', credits: o.credits, status: o.status, phone: '',
          createdAt: o.createdAt, needsReview: false, canCancel: false, sms: const []),
    ]);
    expect(find.text('Failed'), findsOneWidget);
    expect(find.text(''), findsNothing, reason: 'no empty phone line');
    await tester.pumpWidget(const SizedBox());
  });
}
