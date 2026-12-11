import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';

import 'fake_api.dart';
import 'test_app.dart';

final t0 = DateTime.utc(2026, 12, 10, 12, 0, 0);

Future<FakeVesmoApi> open(
  WidgetTester tester,
  List<Order> replies, {
  DateTime Function()? clock,
  bool motion = false,
}) async {
  final a = FakeVesmoApi()
    ..signIn(
      Me(
        id: 'u1',
        email: 'a@x.com',
        name: 'Ada',
        emailVerified: true,
        balance: 500,
      ),
    )
    ..orderReplies = {'o1': replies};
  // A phone-sized screen (412 x 915 dp), like the devices Vesmo targets.
  tester.view.physicalSize = const Size(1236, 2745);
  tester.view.devicePixelRatio = 3;
  addTearDown(tester.view.reset);
  final c = testContainer(a, clock: clock ?? () => t0);
  await c.read(sessionProvider.notifier).signIn('a@x.com', 'x');
  await pumpApp(tester, c, location: '/order/o1', motion: motion);
  await tester.pump();
  await tester.pump();
  return a;
}

int orderCalls(FakeVesmoApi a) => a.calls.where((c) => c == 'order(o1)').length;

void main() {
  testWidgets('showsSimCardAndCountdown', (tester) async {
    var now = t0;
    await open(tester, [
      testOrder(expiresAt: t0.add(const Duration(minutes: 16, seconds: 48))),
    ], clock: () => now);
    expect(find.text('16:48'), findsOneWidget);
    expect(find.text('+44 7700 900461'), findsOneWidget);
    expect(find.text('WhatsApp in United Kingdom'), findsOneWidget);
    expect(find.text('Waiting for the code…'), findsOneWidget);
    now = now.add(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('16:47'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('countdownClampsAtZero', (tester) async {
    await open(tester, [
      testOrder(
        expiresAt: t0.subtract(const Duration(seconds: 30)),
        canCancel: false,
      ),
    ]);
    expect(find.text('0:00'), findsOneWidget);
    expect(
      find.text(
        "Time's up — if no code came, your vCredits are on their way back.",
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(OutlinedButton, 'Cancel'), findsNothing);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('pollsUntilCodeArrives', (tester) async {
    final exp = t0.add(const Duration(minutes: 15));
    final a = await open(tester, [
      testOrder(expiresAt: exp),
      testOrder(expiresAt: exp, sms: [testSms('482913')], canCancel: false),
      testOrder(
        expiresAt: exp,
        status: 'COMPLETED',
        sms: [testSms('482913')],
        canCancel: false,
      ),
    ]);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    expect(find.text('482913'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, 'Copy code'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    final after = orderCalls(a);
    await tester.pump(const Duration(seconds: 9));
    expect(
      orderCalls(a),
      after,
      reason: 'polling stops once the order is finished',
    );
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('copy code puts it on the clipboard', (tester) async {
    final copied = <String>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
      SystemChannels.platform,
      (call) async {
        if (call.method == 'Clipboard.setData') {
          copied.add((call.arguments as Map)['text'] as String);
        }
        return null;
      },
    );
    await open(tester, [
      testOrder(
        status: 'COMPLETED',
        expiresAt: t0.add(const Duration(minutes: 5)),
        sms: [testSms('482913')],
        canCancel: false,
      ),
    ]);
    await tester.tap(find.widgetWithText(FilledButton, 'Copy code'));
    await tester.pump();
    expect(copied, ['482913']);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('resumeRepollsActiveOrder', (tester) async {
    final a = await open(tester, [
      testOrder(expiresAt: t0.add(const Duration(minutes: 15))),
    ]);
    final before = orderCalls(a);
    for (final s in [
      AppLifecycleState.inactive,
      AppLifecycleState.hidden,
      AppLifecycleState.paused,
      AppLifecycleState.hidden,
      AppLifecycleState.inactive,
      AppLifecycleState.resumed,
    ]) {
      tester.binding.handleAppLifecycleStateChanged(s);
    }
    await tester.pump();
    expect(orderCalls(a), before + 1);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('cancelConfirms', (tester) async {
    final a = await open(tester, [
      testOrder(expiresAt: t0.add(const Duration(minutes: 15))),
    ]);
    a.actionResult = testOrder(
      status: 'REFUNDED',
      expiresAt: t0.add(const Duration(minutes: 15)),
      canCancel: false,
    );
    await tester.tap(find.widgetWithText(OutlinedButton, 'Cancel'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    expect(
      find.text('Cancel this number? Your 302 vCredits come back.'),
      findsOneWidget,
    );
    await tester.tap(find.widgetWithText(FilledButton, 'Cancel number'));
    await tester.pump();
    await tester.pump();
    expect(a.calls, contains('cancel(o1)'));
    expect(
      find.text('Refunded — 302 vCredits are back in your wallet.'),
      findsOneWidget,
    );
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('reportProblemOpensSupportAboutThisNumber', (tester) async {
    final done = testOrder(
      status: 'COMPLETED',
      expiresAt: t0.add(const Duration(minutes: 5)),
      sms: [testSms('482913')],
      canCancel: false,
    );
    final a = await open(tester, [done]);
    // The support screen lists the customer's numbers to pick from.
    a.orders_ = [done];
    await tester.tap(find.widgetWithText(OutlinedButton, 'Report a problem'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
    expect(find.text('Message support'), findsOneWidget);
    expect(find.text('WhatsApp in United Kingdom'), findsWidgets);
    await tester.pumpWidget(const SizedBox());
  });

  /// Records haptic feedback the screen asks the phone for.
  List<String> recordHaptics(WidgetTester tester) {
    final calls = <String>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'HapticFeedback.vibrate') calls.add('${call.arguments}');
      return null;
    });
    addTearDown(() => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(SystemChannels.platform, null));
    return calls;
  }

  testWidgets('codeArrivalBuzzesOnce', (tester) async {
    final haptics = recordHaptics(tester);
    final exp = t0.add(const Duration(minutes: 15));
    await open(tester, [
      testOrder(expiresAt: exp),
      testOrder(expiresAt: exp, sms: [testSms('482913')], canCancel: false),
      testOrder(expiresAt: exp, sms: [testSms('482913')], canCancel: false),
    ]);
    expect(haptics, isEmpty);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    expect(haptics, ['HapticFeedbackType.mediumImpact']);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    expect(haptics, ['HapticFeedbackType.mediumImpact'], reason: 'one buzz per code');
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('openingWithCodeDoesNotBuzz', (tester) async {
    final haptics = recordHaptics(tester);
    await open(tester, [
      testOrder(status: 'COMPLETED', expiresAt: t0.add(const Duration(minutes: 5)), sms: [testSms('482913')], canCancel: false),
    ]);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('482913'), findsOneWidget);
    expect(haptics, isEmpty);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('codeDigitsDropIn', (tester) async {
    final exp = t0.add(const Duration(minutes: 15));
    await open(tester, [
      testOrder(expiresAt: exp),
      testOrder(expiresAt: exp, sms: [testSms('482913')], canCancel: false),
    ], motion: true);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.byKey(const ValueKey('code-digits')), findsOneWidget);
    expect(find.text('482913'), findsOneWidget, reason: 'the real, copyable code is always there');
    await tester.pump(const Duration(seconds: 2));
    await tester.pump(); // the frame after the drop ends swaps in the plain code
    expect(find.byKey(const ValueKey('code-digits')), findsNothing);
    expect(find.text('482913'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });
}
