import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'fake_api.dart';
import 'test_app.dart';

double highlightOffset(WidgetTester t) =>
    t.getTopLeft(find.byKey(const ValueKey('tab-highlight'))).dx - t.getTopLeft(find.byKey(const ValueKey('tab-bar'))).dx;

void main() {
  testWidgets('tabHighlightSlidesToTappedTab', (t) async {
    await pumpApp(t, testContainer(FakeVesmoApi()), motion: true);
    await t.pumpAndSettle();
    final home = highlightOffset(t); // padding 6 + the pill's 1 px border
    expect(home, closeTo(7, .5));
    await t.tap(find.byTooltip('Wallet'));
    await t.pump();
    await t.pump(const Duration(milliseconds: 100));
    final mid = highlightOffset(t);
    expect(mid, greaterThan(home));
    expect(mid, lessThan(home + 120));
    await t.pumpAndSettle();
    expect(highlightOffset(t), closeTo(home + 2 * 60, .5));
  });

  testWidgets('tabsCrossFade', (t) async {
    await pumpApp(t, testContainer(FakeVesmoApi()), motion: true);
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Wallet'));
    await t.pump();
    await t.pump(const Duration(milliseconds: 60));
    expect(find.text('Who needs to text you?'), findsOneWidget, reason: 'home is still fading out');
    expect(find.text('Sign in to buy vCredits'), findsOneWidget, reason: 'wallet is fading in');
    await t.pumpAndSettle();
    expect(find.text('Who needs to text you?'), findsNothing);
    expect(find.text('Sign in to buy vCredits'), findsOneWidget);
  });

  testWidgets('tabsKeepTheirPlace', (t) async {
    final r = await pumpApp(t, testContainer(FakeVesmoApi()), motion: true);
    await t.pumpAndSettle();
    r.push('/help');
    await t.pumpAndSettle();
    r.pop();
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Wallet'));
    await t.pumpAndSettle();
    await t.tap(find.byTooltip('Numbers'));
    await t.pumpAndSettle();
    expect(find.text('Who needs to text you?'), findsOneWidget);
  });
}
