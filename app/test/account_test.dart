import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/widgets/error_view.dart';

import 'fake_api.dart';
import 'test_app.dart';

Future<FakeVesmoApi> openAccount(WidgetTester tester, {Me? me, List<Uri>? opened}) async {
  tester.view.physicalSize = const Size(1236, 2745);
  tester.view.devicePixelRatio = 3;
  addTearDown(tester.view.reset);
  final a = FakeVesmoApi();
  if (me != null) a.signIn(me);
  final c = testContainer(a, launcher: (u) async {
    opened?.add(u);
    return true;
  });
  if (me != null) await c.read(sessionProvider.notifier).signIn(me.email, 'x');
  await pumpApp(tester, c, location: '/account');
  await tester.pump();
  return a;
}

final ada = Me(id: 'u1', email: 'ada@example.com', name: 'Ada', emailVerified: true, balance: 0);

void main() {
  testWidgets('guestButtons', (tester) async {
    await openAccount(tester);
    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, 'Create an account'), findsOneWidget);
    expect(find.text('Version 0.1.0'), findsOneWidget);
  });

  testWidgets('signedInDetails', (tester) async {
    await openAccount(tester, me: ada);
    expect(find.text('Ada'), findsOneWidget);
    expect(find.text('ada@example.com'), findsOneWidget);
    expect(find.text('Email verified'), findsOneWidget);
    expect(find.text('Verify email'), findsNothing);
  });

  testWidgets('unverifiedShowsVerifyButton', (tester) async {
    await openAccount(tester, me: Me(id: 'u1', email: 'ada@example.com', name: 'Ada', emailVerified: false, balance: 0));
    expect(find.text('Email verified'), findsNothing);
    expect(find.widgetWithText(OutlinedButton, 'Verify email'), findsOneWidget);
  });

  testWidgets('signOutConfirms', (tester) async {
    final a = await openAccount(tester, me: ada);
    await tester.tap(find.text('Sign out'));
    await tester.pumpAndSettle();
    expect(find.text('Sign out of Vesmo?'), findsOneWidget);
    await tester.tap(find.widgetWithText(FilledButton, 'Sign out'));
    await tester.pumpAndSettle();
    expect(a.calls, contains('logout'));
    expect(find.widgetWithText(FilledButton, 'Sign in'), findsOneWidget);
    expect(find.widgetWithText(OutlinedButton, 'Create an account'), findsOneWidget);
  });

  testWidgets('supportOpensMail', (tester) async {
    final opened = <Uri>[];
    await openAccount(tester, opened: opened);
    await tester.tap(find.text('Help and support'));
    await tester.pump();
    await tester.tap(find.text('Terms'));
    await tester.pump();
    await tester.tap(find.text('Privacy'));
    await tester.pump();
    expect(opened, [
      Uri.parse('mailto:support@techfamz.com'),
      Uri.parse('https://vesmo.techfamz.com/terms'),
      Uri.parse('https://vesmo.techfamz.com/privacy'),
    ]);
  });

  testWidgets('signedOutNoticeShownOnAnyTab', (tester) async {
    final a = await openAccount(tester, me: ada);
    a.fireSignedOut();
    await tester.pump();
    await tester.pump();
    expect(find.text('You were signed out. Please sign in again.'), findsOneWidget);
  });

  testWidgets('panelsShowTapRipples', (tester) async {
    await tester.pumpWidget(MaterialApp(home: Scaffold(body: Panel(child: InkWell(onTap: () {}, child: const Text('row'))))));
    final inner = find.descendant(of: find.byType(Panel), matching: find.byType(Material));
    expect(inner, findsOneWidget, reason: 'ripples must paint above the panel background');
    final m = tester.widget<Material>(inner);
    expect(m.type, MaterialType.transparency);
  });
}
