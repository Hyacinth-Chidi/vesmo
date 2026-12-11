import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/motion/pressable.dart';

import 'confirm_test.dart' as confirm;
import 'fake_api.dart';
import 'test_app.dart';

Pressable pressableAbove(WidgetTester t, Finder f) =>
    t.widget<Pressable>(find.ancestor(of: f, matching: find.byType(Pressable)).first);

Future<void> signedInHome(WidgetTester t) async {
  final a = FakeVesmoApi()
    ..services_ = [Service(slug: 'whatsapp', name: 'WhatsApp', fromCredits: 99, inStock: true, countryCount: 38, popular: true)]
    ..signIn(Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 1240));
  final c = testContainer(a);
  await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
  await pumpApp(t, c, motion: true);
  await t.pumpAndSettle();
}

void main() {
  testWidgets('serviceRowSinksWithHighlight', (t) async {
    await signedInHome(t);
    final p = pressableAbove(t, find.text('WhatsApp'));
    expect(p.scale, .985);
    expect(p.highlight, isTrue);
  });

  testWidgets('homeTileSinks', (t) async {
    await signedInHome(t);
    expect(pressableAbove(t, find.text('Top up')).scale, .94);
  });

  testWidgets('confirmButtonSinks', (t) async {
    await confirm.openSheet(t, confirm.api());
    expect(pressableAbove(t, find.widgetWithText(FilledButton, 'Sign in to buy')).scale, .96);
  });

  testWidgets('countryRowSinksWithHighlight', (t) async {
    await confirm.openSheet(t, confirm.api());
    Navigator.of(t.element(find.text('Sign in to buy'))).pop();
    await t.pumpAndSettle();
    final p = pressableAbove(t, find.text('USA'));
    expect(p.scale, .985);
    expect(p.highlight, isTrue);
  });

  testWidgets('serviceBackSinks', (t) async {
    await confirm.openSheet(t, confirm.api());
    expect(pressableAbove(t, find.byTooltip('Back')).scale, .85);
  });
}
