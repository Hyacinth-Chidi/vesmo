import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/widgets/v_coin.dart';
import 'package:vesmo/ui/widgets/vesmo_logo.dart';

import 'fake_api.dart';
import 'test_app.dart';

List<Service> catalogue() => [
      Service(slug: 'whatsapp', name: 'WhatsApp', fromCredits: 99, inStock: true, countryCount: 38, popular: true),
      Service(slug: 'telegram', name: 'Telegram', fromCredits: 114, inStock: true, countryCount: 21, popular: true),
      Service(slug: 'oldapp', name: 'OldApp', fromCredits: null, inStock: false, countryCount: 0, popular: false),
    ];

void main() {
  testWidgets('guestSeesServicesAndSignIn', (tester) async {
    final api = FakeVesmoApi()..services_ = catalogue();
    await pumpApp(tester, testContainer(api));
    await tester.pumpAndSettle();
    expect(find.text('Who needs to text you?'), findsOneWidget);
    expect(find.text('WhatsApp'), findsWidgets);
    expect(find.text('38 countries'), findsWidgets);
    expect(find.text('99'), findsWidgets);
    expect(find.byType(VCoin), findsWidgets, reason: 'prices carry the V coin');
    expect(find.text('credits'), findsNothing);
    expect(find.text('Out of stock'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, 'Sign in'), findsOneWidget);
    expect(find.byType(VesmoLogo), findsOneWidget);
    expect(find.bySemanticsLabel('Vesmo'), findsOneWidget);
  });

  testWidgets('signedInShowsBalanceAndWaitingNumber', (tester) async {
    final api = FakeVesmoApi()
      ..services_ = catalogue()
      ..signIn(Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 1240))
      ..orders_ = [testOrder(service: 'whatsapp')];
    final c = testContainer(api);
    await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
    await pumpApp(tester, c);
    await tester.pumpAndSettle();
    expect(find.text('1,240'), findsOneWidget);
    expect(find.text('Your vCredits'), findsOneWidget);
    expect(find.text('Ada'), findsOneWidget);
    expect(find.text('1 waiting for a code'), findsOneWidget);
  });

  testWidgets('searchFiltersViaApi', (tester) async {
    final api = FakeVesmoApi()..services_ = catalogue();
    await pumpApp(tester, testContainer(api));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'tele');
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    expect(api.calls, contains('services(q: tele, popular: false)'));
    expect(find.text('WhatsApp'), findsNothing);
    expect(find.text('Telegram'), findsOneWidget);
  });

  testWidgets('tapOpensService', (tester) async {
    final api = FakeVesmoApi()..services_ = catalogue();
    final router = await pumpApp(tester, testContainer(api));
    await tester.pumpAndSettle();
    await tester.tap(find.text('WhatsApp').first);
    await tester.pumpAndSettle();
    expect(currentPath(router), '/service/whatsapp');
  });

  testWidgets('errorThenRetry', (tester) async {
    final api = FakeVesmoApi()
      ..services_ = catalogue()
      ..errors['services'] = [ApiException.network(), ApiException.network()];
    await pumpApp(tester, testContainer(api));
    await tester.pumpAndSettle();
    expect(find.text("Can't reach Vesmo. Check your connection and try again."), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(find.text('WhatsApp'), findsWidgets);
  });

  testWidgets('bottom menu switches tabs', (tester) async {
    final api = FakeVesmoApi()..services_ = catalogue();
    final router = await pumpApp(tester, testContainer(api));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Wallet'));
    await tester.pumpAndSettle();
    expect(currentPath(router), '/wallet');
  });
}
