import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/state/onboarding.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/app.dart';
import 'package:vesmo/ui/router.dart';
import 'package:vesmo/ui/theme.dart';

import 'fake_api.dart';

class MemoryTokenStore implements TokenStore {
  MemoryTokenStore([this.value]);
  String? value;
  final writes = <String?>[];
  @override
  Future<String?> read() async => value;
  @override
  Future<void> write(String? v) async {
    value = v;
    writes.add(v);
  }
}

/// Onboarding's "seen it" flag, in memory. Defaults to seen, so tests start in the app.
class MemoryOnboardingStore implements OnboardingStore {
  MemoryOnboardingStore([this.value = true]);
  bool value;
  @override
  Future<bool> seen() async => value;
  @override
  Future<void> markSeen() async => value = true;
}

ProviderContainer testContainer(FakeVesmoApi api,
        {MemoryTokenStore? store,
        DateTime Function()? clock,
        Future<bool> Function(Uri)? launcher,
        OnboardingStore? onboarding}) =>
    ProviderContainer(overrides: [
      apiProvider.overrideWithValue(api),
      tokenStoreProvider.overrideWithValue(store ?? MemoryTokenStore()),
      onboardingStoreProvider.overrideWithValue(onboarding ?? MemoryOnboardingStore()),
      if (clock != null) clockProvider.overrideWithValue(clock),
      launcherProvider.overrideWithValue(launcher ?? (_) async => true),
    ]);

/// Turns on the phone's "Remove animations" for this test, so springs jump,
/// loops stop and screens fade. Tests that check motion pass `motion: true`.
void reduceMotionFor(WidgetTester tester) {
  tester.platformDispatcher.accessibilityFeaturesTestValue = const FakeAccessibilityFeatures(disableAnimations: true);
  addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
}

/// Pumps [child] inside the app theme with the given container.
Future<void> pumpWith(WidgetTester tester, ProviderContainer c, Widget child, {bool motion = false}) async {
  if (!motion) reduceMotionFor(tester);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: c,
    child: MaterialApp(theme: vesmoTheme(), scrollBehavior: const VesmoScrollBehavior(), home: child),
  ));
  await tester.pump();
}

/// Pumps the full app (router + shell) at [location].
Future<GoRouter> pumpApp(WidgetTester tester, ProviderContainer c, {String location = '/', bool motion = false}) async {
  if (!motion) reduceMotionFor(tester);
  final router = buildRouter(initialLocation: location);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: c,
    child: VesmoMaterialApp(router: router),
  ));
  await tester.pump();
  return router;
}

/// The location of the top-most screen (pushed routes included).
String currentPath(GoRouter r) {
  final c = r.routerDelegate.currentConfiguration;
  return c.matches.isEmpty ? c.uri.toString() : c.last.matchedLocation;
}
