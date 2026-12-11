import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/motion/sheet.dart';

import 'fake_api.dart';
import 'test_app.dart';

Widget opener(WidgetBuilder sheet) => Builder(
      builder: (c) => Scaffold(
        body: Center(child: TextButton(onPressed: () => showVesmoSheet<void>(c, builder: sheet), child: const Text('Open'))),
      ),
    );

/// About as tall as the real sheets (confirm, delete account).
Widget hello(BuildContext _) => const SizedBox(height: 320, child: Center(child: Text('Hello')));

Future<void> open(WidgetTester t, WidgetBuilder sheet, {bool motion = true}) async {
  await pumpWith(t, testContainer(FakeVesmoApi()), opener(sheet), motion: motion);
  await t.tap(find.text('Open'));
  await t.pumpAndSettle();
}

double behindScale(WidgetTester t) => t.widget<Transform>(find.byKey(const ValueKey('sheet-behind'))).transform.entry(0, 0);

void main() {
  testWidgets('sheetOpensAndScrimClosesIt', (t) async {
    await open(t, hello);
    expect(find.text('Hello'), findsOneWidget);
    await t.tapAt(const Offset(10, 10));
    await t.pumpAndSettle();
    expect(find.text('Hello'), findsNothing);
  });

  testWidgets('flingDownClosesSheet', (t) async {
    await open(t, hello);
    await t.fling(find.text('Hello'), const Offset(0, 300), 1500);
    await t.pumpAndSettle();
    expect(find.text('Hello'), findsNothing);
  });

  testWidgets('smallDragSpringsBack', (t) async {
    await open(t, hello);
    await t.drag(find.text('Hello'), const Offset(0, 30));
    await t.pumpAndSettle();
    expect(find.text('Hello'), findsOneWidget);
  });

  testWidgets('appBehindShrinks', (t) async {
    await open(t, hello);
    expect(behindScale(t), closeTo(.925, .001));
  });

  testWidgets('accountSheetShrinksTabBarToo', (t) async {
    final a = FakeVesmoApi()..signIn(Me(id: 'u1', email: 'ada@example.com', name: 'Ada', emailVerified: true, balance: 1000));
    final c = testContainer(a);
    await c.read(sessionProvider.notifier).signIn('ada@example.com', 'x');
    await pumpApp(t, c, location: '/account', motion: true);
    await t.pumpAndSettle();
    await t.tap(find.text('Delete account'));
    await t.pumpAndSettle();
    expect(find.text('Delete your account?'), findsOneWidget);
    expect(find.ancestor(of: find.byTooltip('Wallet'), matching: find.byKey(const ValueKey('sheet-behind'))), findsOneWidget);
  });

  testWidgets('sheetStaysAboveKeyboard', (t) async {
    t.view.viewInsets = const FakeViewPadding(bottom: 900); // 300 logical at dpr 3
    addTearDown(t.view.resetViewInsets);
    await open(t, (_) => Column(mainAxisSize: MainAxisSize.min, children: [
          const TextField(),
          FilledButton(onPressed: () {}, child: const Text('Go')),
        ]));
    final screenHeight = t.view.physicalSize.height / t.view.devicePixelRatio;
    expect(t.getBottomLeft(find.text('Go')).dy, lessThanOrEqualTo(screenHeight - 300));
  });

  testWidgets('reducedMotionSheetFades', (t) async {
    await open(t, hello, motion: false);
    expect(find.text('Hello'), findsOneWidget);
    expect(find.byKey(const ValueKey('sheet-behind')), findsNothing);
  });
}
