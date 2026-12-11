import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/ui/onboarding/onboarding_screen.dart';

import 'fake_api.dart';
import 'test_app.dart';

const p1 = 'A number for every app that needs to text you.';
const p1body = 'WhatsApp, Telegram, Google and hundreds more. Your own number stays private.';
const p2 = 'Pick a country. The code shows up in seconds.';
const p2body = 'See the price and how often codes arrive before you buy.';
const p3 = 'No code? Your vCredits come back.';
const p3body = 'Pay in naira. No code in time means an automatic refund.';

/// Visible on screen (not just laid out next door by the pager).
Finder shown(String text) => find.text(text).hitTestable();

Future<(List<OnboardingExit>, GlobalKey<OnboardingScreenState>)> pumpOnboarding(WidgetTester t, {bool motion = false}) async {
  t.view.physicalSize = const Size(1236, 2745);
  t.view.devicePixelRatio = 3;
  addTearDown(t.view.reset);
  final exits = <OnboardingExit>[];
  final key = GlobalKey<OnboardingScreenState>();
  await pumpWith(t, testContainer(FakeVesmoApi()), OnboardingScreen(key: key, onDone: exits.add), motion: motion);
  return (exits, key);
}

Future<void> settle(WidgetTester t, {bool motion = false}) async {
  if (motion) {
    await t.pump(const Duration(seconds: 2));
    await t.pump();
  } else {
    await t.pumpAndSettle();
  }
}

void main() {
  testWidgets('showsThreePagesWithApprovedCopy', (t) async {
    await pumpOnboarding(t);
    await t.pumpAndSettle();
    expect(shown(p1), findsOneWidget);
    expect(shown(p1body), findsOneWidget);
    await t.tap(find.text('Next'));
    await t.pumpAndSettle();
    expect(shown(p2), findsOneWidget);
    expect(shown(p2body), findsOneWidget);
    await t.tap(find.text('Next'));
    await t.pumpAndSettle();
    expect(shown(p3), findsOneWidget);
    expect(shown(p3body), findsOneWidget);
    expect(shown('Create an account'), findsOneWidget);
    expect(shown('I have an account'), findsOneWidget);
    expect(shown('Look around first'), findsOneWidget);
    expect(shown('Skip'), findsNothing);
    expect(shown('Next'), findsNothing);
  });

  testWidgets('swipeChangesPage', (t) async {
    await pumpOnboarding(t);
    await t.pumpAndSettle();
    await t.fling(find.byType(PageView), const Offset(-300, 0), 1000);
    await t.pumpAndSettle();
    expect(shown(p2), findsOneWidget);
  });

  testWidgets('buttonsReportTheirExit', (t) async {
    final (exits, _) = await pumpOnboarding(t);
    await t.pumpAndSettle();
    await t.tap(find.text('Skip'));
    expect(exits, [OnboardingExit.lookAround]);
    await t.tap(find.text('Next'));
    await t.pumpAndSettle();
    await t.tap(find.text('Next'));
    await t.pumpAndSettle();
    await t.tap(shown('Create an account'));
    await t.tap(shown('I have an account'));
    await t.tap(shown('Look around first'));
    expect(exits, [OnboardingExit.lookAround, OnboardingExit.createAccount, OnboardingExit.signIn, OnboardingExit.lookAround]);
  });

  testWidgets('rapidNextStopsOnLastPage', (t) async {
    final (exits, _) = await pumpOnboarding(t, motion: true);
    await settle(t, motion: true);
    for (var i = 0; i < 5; i++) {
      await t.tap(find.text('Next'), warnIfMissed: false);
      await t.pump(const Duration(milliseconds: 30));
    }
    await settle(t, motion: true);
    expect(shown(p3), findsOneWidget);
    expect(exits, isEmpty, reason: 'fast taps on Next never press "Create an account" underneath');
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('parallaxMovesLayersAtDifferentSpeeds', (t) async {
    await pumpOnboarding(t, motion: true);
    await settle(t, motion: true);
    final mark0 = t.getTopLeft(find.byKey(const ValueKey('layer-mark'))).dx;
    final tile0 = t.getTopLeft(find.byKey(const ValueKey('layer-whatsapp'))).dx;
    final g = await t.startGesture(t.getCenter(find.byType(PageView)));
    await g.moveBy(const Offset(-20, 0));
    await g.moveBy(const Offset(-130, 0));
    await t.pump();
    final markMoved = t.getTopLeft(find.byKey(const ValueKey('layer-mark'))).dx - mark0;
    final tileMoved = t.getTopLeft(find.byKey(const ValueKey('layer-whatsapp'))).dx - tile0;
    expect((markMoved - tileMoved).abs(), greaterThan(20), reason: 'nearer things move faster: $markMoved vs $tileMoved');
    await g.up();
    await t.pumpWidget(const SizedBox());
  });

  testWidgets('previousPageGoesBack', (t) async {
    final (_, key) = await pumpOnboarding(t);
    await t.pumpAndSettle();
    expect(key.currentState!.previousPage(), isFalse, reason: 'page 1 has nothing before it');
    await t.tap(find.text('Next'));
    await t.pumpAndSettle();
    expect(key.currentState!.previousPage(), isTrue);
    await t.pumpAndSettle();
    expect(shown(p1), findsOneWidget);
  });
}
