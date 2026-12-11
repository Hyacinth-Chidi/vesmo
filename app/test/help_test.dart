import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';

import 'fake_api.dart';
import 'test_app.dart';

final ada = Me(id: 'u1', email: 'ada@example.com', name: 'Ada', emailVerified: true, balance: 698);

Future<(FakeVesmoApi, dynamic)> openAt(WidgetTester tester, String location, {bool signedIn = true, void Function(FakeVesmoApi)? setup}) async {
  tester.view.physicalSize = const Size(1236, 2745);
  tester.view.devicePixelRatio = 3;
  addTearDown(tester.view.reset);
  final a = FakeVesmoApi();
  if (signedIn) a.signIn(ada);
  setup?.call(a);
  final c = testContainer(a);
  if (signedIn) await c.read(sessionProvider.notifier).signIn(ada.email, 'x');
  final router = await pumpApp(tester, c, location: location);
  await tester.pumpAndSettle();
  return (a, router);
}

void main() {
  testWidgets('helpShowsQuestionsAndConversations', (tester) async {
    await openAt(tester, '/help', setup: (a) => a.supportThreads_ = [
          testThread(id: 't1', topic: 'payment', status: 'answered', unread: true,
              last: testSupportMessage('Your 500 vCredits are in now.', author: 'support')),
          testThread(id: 't2', topic: 'number', status: 'open', last: testSupportMessage('The code never came')),
        ]);
    expect(find.text('Common questions'), findsOneWidget);
    expect(find.text("My code didn't arrive"), findsOneWidget);
    expect(find.text('Payment or vCredits'), findsOneWidget);
    expect(find.text('Replied'), findsOneWidget);
    expect(find.text('Waiting for us'), findsOneWidget);
    expect(find.byKey(const ValueKey('unread-t1')), findsOneWidget);
    expect(find.byKey(const ValueKey('unread-t2')), findsNothing);
    expect(find.widgetWithText(FilledButton, 'Message support'), findsOneWidget);
  });

  testWidgets('guestSeesSignInPrompt', (tester) async {
    await openAt(tester, '/help', signedIn: false);
    expect(find.text("My code didn't arrive"), findsOneWidget);
    expect(find.text('Sign in to message support'), findsOneWidget);
    expect(find.widgetWithText(FilledButton, 'Message support'), findsNothing);
  });

  testWidgets('sendNeedsTopicAndMessage', (tester) async {
    await openAt(tester, '/help/new');
    final send = find.widgetWithText(FilledButton, 'Send');
    expect(tester.widget<FilledButton>(send).onPressed, isNull);
    await tester.tap(find.text('My account'));
    await tester.pump();
    expect(tester.widget<FilledButton>(send).onPressed, isNull, reason: 'message still empty');
    await tester.enterText(find.byKey(const ValueKey('support-body')), 'How do I change my email?');
    await tester.pump();
    expect(tester.widget<FilledButton>(send).onPressed, isNotNull);
  });

  testWidgets('newConversationAboutANumberOpensTheThread', (tester) async {
    final (a, router) = await openAt(tester, '/help/new?order=o1', setup: (a) {
      a.orders_ = [testOrder(id: 'o1', status: 'COMPLETED', service: 'whatsapp', country: 'usa')];
    });
    expect(find.text('WhatsApp in USA'), findsOneWidget, reason: 'the number is preselected');
    await tester.enterText(find.byKey(const ValueKey('support-body')), 'The code was not mine');
    await tester.pump();
    await tester.tap(find.widgetWithText(FilledButton, 'Send'));
    await tester.pumpAndSettle();
    expect(a.calls, contains('createSupportThread(number, o1, The code was not mine)'));
    expect(currentPath(router), '/help/t-new');
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('conversationShowsMessagesAndSendsAReply', (tester) async {
    final (a, _) = await openAt(tester, '/help/t1', setup: (a) => a.supportThreadById = {
          't1': testThread(id: 't1', topic: 'number', status: 'answered', messages: [
            testSupportMessage('The code never came'),
            testSupportMessage('Your vCredits went back at 11:01.', author: 'support', id: 2),
          ]),
        });
    expect(find.text('A number or code'), findsOneWidget);
    expect(find.text('The code never came'), findsOneWidget);
    expect(find.text('Your vCredits went back at 11:01.'), findsOneWidget);
    expect(find.text('Vesmo support'), findsOneWidget);
    await tester.enterText(find.byKey(const ValueKey('reply-field')), 'Thank you!');
    await tester.tap(find.byTooltip('Send'));
    await tester.pumpAndSettle();
    expect(a.calls, contains('sendSupportMessage(t1, Thank you!)'));
    expect(find.text('Thank you!'), findsOneWidget);
    await tester.pumpWidget(const SizedBox());
  });

  testWidgets('accountShowsDotForUnreadReply', (tester) async {
    tester.view.physicalSize = const Size(1236, 2745);
    tester.view.devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    final me = Me(id: 'u1', email: 'ada@example.com', name: 'Ada', emailVerified: true, balance: 0, supportUnread: 1);
    final a = FakeVesmoApi()..signIn(me);
    final c = testContainer(a);
    await c.read(sessionProvider.notifier).signIn(me.email, 'x');
    await pumpApp(tester, c, location: '/account');
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('support-dot')), findsOneWidget);
    expect(find.byKey(const ValueKey('account-tab-dot')), findsOneWidget);
  });
}
