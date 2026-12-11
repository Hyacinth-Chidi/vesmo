import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/motion/gain_chip.dart';
import 'package:vesmo/ui/motion/rolling_number.dart';

import 'fake_api.dart';
import 'test_app.dart';

const rolling = ValueKey('rolling');

Future<ValueNotifier<int>> pumpNumber(WidgetTester t, int start, {List<int>? gains, bool motion = true}) async {
  final v = ValueNotifier(start);
  await pumpWith(
    t,
    testContainer(FakeVesmoApi()),
    Scaffold(
      body: Center(
        child: ValueListenableBuilder<int>(
          valueListenable: v,
          builder: (_, n, _) => RollingNumber(n, style: const TextStyle(fontSize: 40), onGain: gains?.add),
        ),
      ),
    ),
    motion: motion,
  );
  return v;
}

void main() {
  testWidgets('firstBuildShowsNumberStill', (t) async {
    await pumpNumber(t, 1250);
    expect(find.text('1,250'), findsOneWidget);
    expect(find.byKey(rolling), findsNothing);
  });

  testWidgets('changeRollsThenSettlesOnNewValue', (t) async {
    final v = await pumpNumber(t, 1250);
    v.value = 948;
    await t.pump();
    await t.pump(const Duration(milliseconds: 50));
    expect(find.byKey(rolling), findsOneWidget);
    await t.pumpAndSettle();
    expect(find.byKey(rolling), findsNothing);
    expect(find.text('948'), findsOneWidget);
  });

  testWidgets('rollsAcrossDigitCount', (t) async {
    final v = await pumpNumber(t, 948);
    v.value = 1250;
    await t.pumpAndSettle();
    expect(find.text('1,250'), findsOneWidget);
    v.value = 1000000;
    await t.pumpAndSettle();
    expect(find.text('1,000,000'), findsOneWidget);
    v.value = 7;
    await t.pumpAndSettle();
    expect(find.text('7'), findsOneWidget);
  });

  testWidgets('gainCallbackOnlyOnIncrease', (t) async {
    final gains = <int>[];
    final v = await pumpNumber(t, 948, gains: gains);
    expect(gains, isEmpty, reason: 'not on the first build');
    v.value = 1250;
    await t.pumpAndSettle();
    expect(gains, [302]);
    v.value = 948;
    await t.pumpAndSettle();
    expect(gains, [302], reason: 'spending is not a gain');
  });

  testWidgets('reducedMotionJumps', (t) async {
    final v = await pumpNumber(t, 1250, motion: false);
    v.value = 948;
    await t.pump();
    expect(find.byKey(rolling), findsNothing);
    expect(find.text('948'), findsOneWidget);
  });

  testWidgets('gainChipShowsThenHides', (t) async {
    await pumpWith(t, testContainer(FakeVesmoApi()), const Scaffold(body: Center(child: GainChip(amount: 302))), motion: true);
    await t.pump(const Duration(milliseconds: 300));
    expect(find.text('+V 302'), findsOneWidget);
    await t.pump(const Duration(seconds: 3));
    expect(find.text('+V 302'), findsNothing);
  });

  testWidgets('homeShowsGainChipWhenBalanceRises', (t) async {
    final a = FakeVesmoApi()..signIn(Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 948));
    final c = testContainer(a);
    await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
    await pumpApp(t, c, motion: true);
    await t.pumpAndSettle();
    expect(find.text('948'), findsOneWidget);
    expect(find.text('+V 302'), findsNothing, reason: 'no chip on first show');
    a.me_ = Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 1250);
    await c.read(sessionProvider.notifier).refreshMe();
    await t.pump();
    await t.pump(const Duration(milliseconds: 300));
    expect(find.text('+V 302'), findsOneWidget);
    await t.pumpAndSettle();
    expect(find.text('1,250'), findsOneWidget);
  });
}
