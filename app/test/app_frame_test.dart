import 'package:cupertino_ui/cupertino_ui.dart' show CupertinoPageTransition;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/ui/motion/page_transitions.dart';
import 'package:vesmo/ui/theme.dart';

import 'fake_api.dart';
import 'test_app.dart';

void main() {
  test('noRipples', () => expect(vesmoTheme().splashFactory, NoSplash.splashFactory));

  test('androidUsesIphoneTransitions', () {
    expect(vesmoTheme().pageTransitionsTheme.builders[TargetPlatform.android], isA<VesmoPageTransitionsBuilder>());
  });

  testWidgets('scrollingBounces', (t) async {
    late BuildContext ctx;
    await pumpWith(t, testContainer(FakeVesmoApi()), Builder(builder: (c) {
      ctx = c;
      return const SizedBox();
    }));
    expect(ScrollConfiguration.of(ctx).getScrollPhysics(ctx), isA<BouncingScrollPhysics>());
  });

  testWidgets('pushedScreenDimsTheOneBehind', (t) async {
    final r = await pumpApp(t, testContainer(FakeVesmoApi()), motion: true);
    await t.pumpAndSettle();
    r.push('/help');
    await t.pumpAndSettle();
    final dims = t
        .widgetList<FadeTransition>(find.byKey(const ValueKey('page-dim'), skipOffstage: false))
        .map((f) => f.opacity.value)
        .toList();
    expect(dims.any((v) => (v - .45).abs() < .001), isTrue, reason: 'the screen behind is dimmed: $dims');
    expect(dims.contains(0.0), isTrue, reason: 'the screen on top is not: $dims');
  });

  testWidgets('reducedMotionFadesScreens', (t) async {
    final r = await pumpApp(t, testContainer(FakeVesmoApi()));
    await t.pumpAndSettle();
    r.push('/help');
    await t.pump(const Duration(milliseconds: 100));
    expect(find.byType(CupertinoPageTransition), findsNothing);
    await t.pumpAndSettle();
  });
}
