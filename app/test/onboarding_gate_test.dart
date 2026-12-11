import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/state/onboarding.dart';
import 'package:vesmo/ui/app.dart';
import 'package:vesmo/ui/onboarding/onboarding_gate.dart';
import 'package:vesmo/ui/router.dart';

import 'fake_api.dart';
import 'test_app.dart';

const page1 = 'A number for every app that needs to text you.';
const home = 'Who needs to text you?';
const page3 = 'No code? Your vCredits come back.';

class BrokenOnboardingStore implements OnboardingStore {
  @override
  Future<bool> seen() async => throw Exception('keystore unavailable');
  @override
  Future<void> markSeen() async => throw Exception('keystore unavailable');
}

/// Pumps the real app frame with the onboarding gate on top of the router.
Future<GoRouter> pumpGate(WidgetTester t, ProviderContainer c, {bool motion = false}) async {
  if (!motion) reduceMotionFor(t);
  t.view.physicalSize = const Size(1236, 2745);
  t.view.devicePixelRatio = 3;
  addTearDown(t.view.reset);
  final router = buildRouter();
  await t.pumpWidget(UncontrolledProviderScope(
    container: c,
    child: VesmoMaterialApp(router: router, builder: (context, child) => OnboardingGate(router: router, child: child!)),
  ));
  if (motion) {
    await t.pump(const Duration(seconds: 1)); // onboarding's art floats forever
  } else {
    await t.pumpAndSettle();
  }
  return router;
}

Future<void> toLastPage(WidgetTester t) async {
  await t.tap(find.text('Next'));
  await t.pumpAndSettle();
  await t.tap(find.text('Next'));
  await t.pumpAndSettle();
}

void main() {
  testWidgets('firstLaunchSignedOutShowsOnboarding', (t) async {
    await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: MemoryOnboardingStore(false)));
    expect(find.text(page1), findsOneWidget);
    expect(find.text(home), findsNothing);
  });

  testWidgets('seenSkipsOnboarding', (t) async {
    await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: MemoryOnboardingStore(true)));
    expect(find.text(page1), findsNothing);
    expect(find.text(home), findsOneWidget);
  });

  testWidgets('signedInNeverSeesOnboarding', (t) async {
    await pumpGate(t, testContainer(FakeVesmoApi(), store: MemoryTokenStore('r1'), onboarding: MemoryOnboardingStore(false)));
    expect(find.text(page1), findsNothing);
    expect(find.text(home), findsOneWidget);
  });

  testWidgets('storeErrorSkipsOnboarding', (t) async {
    await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: BrokenOnboardingStore()));
    expect(find.text(home), findsOneWidget);
  });

  testWidgets('lookAroundMarksSeenAndShowsHome', (t) async {
    final store = MemoryOnboardingStore(false);
    await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: store));
    await t.tap(find.text('Skip'));
    await t.pumpAndSettle();
    expect(find.text(home), findsOneWidget);
    expect(find.text(page1), findsNothing);
    expect(store.value, isTrue);
  });

  testWidgets('createAccountOpensRegister', (t) async {
    final r = await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: MemoryOnboardingStore(false)));
    await toLastPage(t);
    await t.tap(find.text('Create an account'));
    await t.pumpAndSettle();
    expect(currentPath(r), '/register');
    r.pop();
    await t.pumpAndSettle();
    expect(currentPath(r), '/');
    expect(find.text(home), findsOneWidget);
  });

  testWidgets('iHaveAnAccountOpensSignIn', (t) async {
    final r = await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: MemoryOnboardingStore(false)));
    await toLastPage(t);
    await t.tap(find.text('I have an account'));
    await t.pumpAndSettle();
    expect(currentPath(r), '/sign-in');
  });

  testWidgets('systemBackGoesToPreviousPage', (t) async {
    await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: MemoryOnboardingStore(false)));
    await t.tap(find.text('Next'));
    await t.pumpAndSettle();
    expect(find.text(page1).hitTestable(), findsNothing);
    await t.binding.handlePopRoute();
    await t.pumpAndSettle();
    expect(find.text(page1).hitTestable(), findsOneWidget);
  });

  testWidgets('leavingZoomsAwayIntoTheApp', (t) async {
    final r = await pumpGate(t, testContainer(FakeVesmoApi(), onboarding: MemoryOnboardingStore(false)), motion: true);
    for (var i = 0; i < 2; i++) {
      await t.tap(find.text('Next'));
      await t.pump(const Duration(seconds: 1));
    }
    await t.pump(const Duration(seconds: 1));
    await t.tap(find.text('Create an account'));
    await t.pump(const Duration(milliseconds: 120));
    expect(find.text(page3, skipOffstage: false), findsOneWidget, reason: 'onboarding is still zooming away');
    expect(find.text(home), findsOneWidget, reason: 'the app grows in beneath it');
    await t.pump(const Duration(seconds: 2));
    await t.pump(const Duration(seconds: 1));
    expect(find.text(page3, skipOffstage: false), findsNothing);
    expect(currentPath(r), '/register');
    r.pop();
    await t.pump(const Duration(seconds: 1));
    expect(currentPath(r), '/');
    await t.pumpWidget(const SizedBox());
  });
}
