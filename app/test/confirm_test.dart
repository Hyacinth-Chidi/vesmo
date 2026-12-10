import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';

import 'fake_api.dart';
import 'test_app.dart';

FakeVesmoApi api({int? balance}) {
  final a = FakeVesmoApi()
    ..services_ = [Service(slug: 'whatsapp', name: 'WhatsApp', fromCredits: 99, inStock: true, countryCount: 1, popular: true)]
    ..countriesBySlug = {
      'whatsapp': [Country(slug: 'usa', name: 'USA', iso: 'us', prefix: '+1', credits: 302, successRate: 80, inStock: true)],
    }
    ..buyResult = testOrder(id: 'o1');
  if (balance != null) a.signIn(Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: balance));
  return a;
}

Future<dynamic> openSheet(WidgetTester tester, FakeVesmoApi a) async {
  final c = testContainer(a);
  if (a.signedIn) await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
  final router = await pumpApp(tester, c, location: '/service/whatsapp');
  await tester.pumpAndSettle();
  await tester.tap(find.text('USA'));
  await tester.pumpAndSettle();
  return router;
}

List<String> buys(FakeVesmoApi a) => a.calls.where((c) => c.startsWith('buy(')).toList();

void main() {
  testWidgets('guestMustSignIn', (tester) async {
    final a = api();
    a.me_ = Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 1000);
    await openSheet(tester, a);
    expect(find.text('If no code arrives in time, your vCredits come back automatically.'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in to buy'));
    await tester.pumpAndSettle();
    expect(buys(a), isEmpty);
    await tester.enterText(find.widgetWithText(TextField, 'Email'), 'a@x.com');
    await tester.enterText(find.widgetWithText(TextField, 'Password'), 'password123');
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in'));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(FilledButton, 'Buy for 302 vCredits'), findsOneWidget);
  });

  testWidgets('registerFromSheetAsksForCodeThenReturns', (tester) async {
    final a = api();
    a.me_ = Me(id: 'u1', email: 'new@x.com', name: 'New', emailVerified: false, balance: 0);
    await openSheet(tester, a);
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in to buy'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Create an account'));
    await tester.pumpAndSettle();
    await tester.enterText(find.widgetWithText(TextField, 'Name'), 'New');
    await tester.enterText(find.widgetWithText(TextField, 'Email'), 'new@x.com');
    await tester.enterText(find.widgetWithText(TextField, 'Password'), 'password123');
    await tester.tap(find.widgetWithText(FilledButton, 'Create account'));
    await tester.pumpAndSettle();
    expect(find.text('Verify your email'), findsOneWidget, reason: 'the emailed code is asked for right away');
    await tester.enterText(find.byType(TextField), '123456');
    await tester.tap(find.widgetWithText(FilledButton, 'Verify'));
    await tester.pumpAndSettle();
    expect(a.calls, contains('verifyEmail(123456)'));
    expect(find.text('You need 302 more vCredits'), findsOneWidget, reason: 'back on the sheet, signed in');
  });

  testWidgets('lowBalanceOffersTopUp', (tester) async {
    final router = await openSheet(tester, api(balance: 240));
    expect(find.text('You need 62 more vCredits'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Top up'));
    await tester.pumpAndSettle();
    expect(currentPath(router), '/wallet');
  });

  testWidgets('buyTwiceSendsSameKeyOnce', (tester) async {
    final a = api(balance: 1000)..buyGate = Completer<void>();
    await openSheet(tester, a);
    final btn = find.widgetWithText(FilledButton, 'Buy for 302 vCredits');
    await tester.tap(btn);
    await tester.pump();
    await tester.tap(find.byType(FilledButton), warnIfMissed: false);
    await tester.pump();
    expect(buys(a), hasLength(1));
    expect(tester.widget<FilledButton>(find.byType(FilledButton)).onPressed, isNull);
    a.errors['buy'] = [ApiException.network()];
    a.buyGate!.complete();
    await tester.pumpAndSettle();
    expect(find.text("Can't reach Vesmo. Check your connection and try again."), findsOneWidget);
    a.buyGate = null;
    await tester.tap(find.widgetWithText(FilledButton, 'Buy for 302 vCredits'));
    await tester.pumpAndSettle();
    final all = buys(a);
    expect(all, hasLength(2));
    expect(all[0].split(', ').last, all[1].split(', ').last); // same idempotency key
  });

  testWidgets('priceChangedNeedsReconfirm', (tester) async {
    final a = api(balance: 1000)
      ..errors['buy'] = [ApiException(409, 'price_changed', 'The price has changed.', {'current_credits': 320})];
    await openSheet(tester, a);
    await tester.tap(find.widgetWithText(FilledButton, 'Buy for 302 vCredits'));
    await tester.pumpAndSettle();
    expect(find.text('The price is now 320 vCredits.'), findsOneWidget);
    expect(buys(a), hasLength(1));
    await tester.tap(find.widgetWithText(FilledButton, 'Buy for 320 vCredits'));
    await tester.pumpAndSettle();
    final all = buys(a);
    expect(all, hasLength(2));
    expect(all[1], contains(', 320, '));
    expect(all[0].split(', ').last, all[1].split(', ').last);
  });

  testWidgets('successOpensOrder', (tester) async {
    final router = await openSheet(tester, api(balance: 1000));
    await tester.tap(find.widgetWithText(FilledButton, 'Buy for 302 vCredits'));
    await tester.pumpAndSettle();
    expect(currentPath(router), '/order/o1');
  });

  testWidgets('no numbers and too many active are explained', (tester) async {
    final a = api(balance: 1000)
      ..errors['buy'] = [
        ApiException(409, 'no_numbers', 'No numbers available right now. Try another country.'),
        ApiException(409, 'too_many_active', 'Finish or cancel a number first.'),
      ];
    await openSheet(tester, a);
    await tester.tap(find.widgetWithText(FilledButton, 'Buy for 302 vCredits'));
    await tester.pumpAndSettle();
    expect(find.text('No numbers available right now. Try another country.'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Buy for 302 vCredits'));
    await tester.pumpAndSettle();
    expect(find.text('Finish or cancel a number first.'), findsOneWidget);
    expect(find.text('See my numbers'), findsOneWidget);
  });
}
