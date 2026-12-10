import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/ui/widgets/v_coin.dart';

import 'fake_api.dart';
import 'test_app.dart';

Country country(String slug, String name, int credits, {bool inStock = true, double? rate = 82.4, String prefix = '+1'}) =>
    Country(slug: slug, name: name, iso: '', prefix: prefix, credits: credits, successRate: rate, inStock: inStock);

FakeVesmoApi api() => FakeVesmoApi()
  ..services_ = [Service(slug: 'whatsapp', name: 'WhatsApp', fromCredits: 99, inStock: true, countryCount: 3, popular: true)]
  ..countriesBySlug = {
    'whatsapp': [
      country('usa', 'USA', 302),
      country('england', 'England', 400, inStock: false, prefix: '+44'),
      country('nigeria', 'Nigeria', 99, rate: null, prefix: '+234'),
    ],
  };

void main() {
  testWidgets('listsCountriesWithOutOfStockLast', (tester) async {
    await pumpApp(tester, testContainer(api()), location: '/service/whatsapp');
    await tester.pumpAndSettle();
    final usa = tester.getTopLeft(find.text('USA')).dy;
    final nigeria = tester.getTopLeft(find.text('Nigeria')).dy;
    final england = tester.getTopLeft(find.text('England')).dy;
    expect(england, greaterThan(usa));
    expect(england, greaterThan(nigeria));
    expect(find.text('Out of stock'), findsOneWidget);
    await tester.tap(find.text('England'));
    await tester.pumpAndSettle();
    expect(find.text('WhatsApp in England'), findsNothing);
  });

  testWidgets('sortTogglesRequest', (tester) async {
    final a = api();
    await pumpApp(tester, testContainer(a), location: '/service/whatsapp');
    await tester.pumpAndSettle();
    expect(a.calls, contains('countries(whatsapp, sort: success, q: )'));
    await tester.tap(find.text('Lowest price'));
    await tester.pumpAndSettle();
    expect(a.calls, contains('countries(whatsapp, sort: price, q: )'));
  });

  testWidgets('successRateShown', (tester) async {
    await pumpApp(tester, testContainer(api()), location: '/service/whatsapp');
    await tester.pumpAndSettle();
    expect(find.text('82% success'), findsWidgets);
    expect(find.text('302'), findsOneWidget);
    expect(find.byType(VCoin), findsWidgets);
    expect(find.text('credits'), findsNothing);
  });

  testWidgets('country search asks the API', (tester) async {
    final a = api();
    await pumpApp(tester, testContainer(a), location: '/service/whatsapp');
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'nig');
    await tester.pump(const Duration(milliseconds: 350));
    await tester.pumpAndSettle();
    expect(a.calls, contains('countries(whatsapp, sort: success, q: nig)'));
  });

  testWidgets('tapOpensConfirm', (tester) async {
    await pumpApp(tester, testContainer(api()), location: '/service/whatsapp');
    await tester.pumpAndSettle();
    await tester.tap(find.text('USA'));
    await tester.pumpAndSettle();
    expect(find.text('WhatsApp in USA'), findsOneWidget);
  });
}
