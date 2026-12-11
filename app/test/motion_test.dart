import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/ui/motion/pressable.dart';
import 'package:vesmo/ui/motion/springs.dart';

double pressScale(WidgetTester t) => t
    .widget<Transform>(find.descendant(of: find.byType(Pressable), matching: find.byType(Transform)).first)
    .transform
    .entry(0, 0);

Widget box({double scale = .9}) => Directionality(
      textDirection: TextDirection.ltr,
      child: Center(child: Pressable(scale: scale, child: const SizedBox(width: 100, height: 100))),
    );

void main() {
  test('springCurveEndsAtOne', () {
    expect(SpringCurve(VesmoSprings.enter).transform(0), 0);
    expect(SpringCurve(VesmoSprings.enter).transform(1), 1);
    final peak = [for (var i = 1; i < 100; i++) SpringCurve(VesmoSprings.pop).transform(i / 100)].reduce(max);
    expect(peak, greaterThan(1), reason: 'bouncy springs overshoot');
  });

  test('settleTimeIsPositiveAndBounded', () {
    final d = settleTime(VesmoSprings.enter);
    expect(d, greaterThan(Duration.zero));
    expect(d, lessThanOrEqualTo(const Duration(seconds: 3)));
  });

  testWidgets('pressableSinksAndSpringsBack', (t) async {
    await t.pumpWidget(box());
    final g = await t.startGesture(t.getCenter(find.byType(Pressable)));
    await t.pump();
    await t.pump(const Duration(milliseconds: 300));
    expect(pressScale(t), closeTo(.9, .01));
    await g.up();
    await t.pumpAndSettle();
    expect(pressScale(t), 1);
  });

  testWidgets('pressableCancelsWhenFingerMoves', (t) async {
    await t.pumpWidget(box());
    final g = await t.startGesture(t.getCenter(find.byType(Pressable)));
    await t.pump();
    await t.pump(const Duration(milliseconds: 300));
    await g.moveBy(const Offset(0, 30));
    await t.pumpAndSettle();
    expect(pressScale(t), 1);
    await g.up();
  });

  testWidgets('pressableDoesNotScaleWhenMotionReduced', (t) async {
    t.platformDispatcher.accessibilityFeaturesTestValue = const FakeAccessibilityFeatures(disableAnimations: true);
    addTearDown(t.platformDispatcher.clearAccessibilityFeaturesTestValue);
    await t.pumpWidget(MediaQuery.fromView(view: t.view, child: box()));
    final g = await t.startGesture(t.getCenter(find.byType(Pressable)));
    await t.pump();
    await t.pump(const Duration(milliseconds: 300));
    expect(pressScale(t), 1);
    await g.up();
  });

  testWidgets('disabledButtonDoesNotSink', (t) async {
    await t.pumpWidget(const MaterialApp(
      home: Center(child: Pressable(child: FilledButton(onPressed: null, child: Text('Buy')))),
    ));
    final g = await t.startGesture(t.getCenter(find.text('Buy')));
    await t.pump();
    await t.pump(const Duration(milliseconds: 300));
    expect(pressScale(t), 1);
    await g.up();
  });
}
