import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/screens/sign_in_screen.dart';
import 'package:vesmo/ui/screens/verify_email_screen.dart';
import 'package:vesmo/ui/screens/register_screen.dart';
import 'package:vesmo/ui/screens/forgot_password_screen.dart';

import 'fake_api.dart';
import 'test_app.dart';

void main() {
  testWidgets('signInSubmits', (tester) async {
    final api = FakeVesmoApi()..me_ = Me(id: 'u1', email: 'a@x.com', name: 'Ada', emailVerified: true, balance: 0);
    final c = testContainer(api);
    var done = 0;
    await pumpWith(tester, c, SignInScreen(onDone: () => done++));
    await tester.enterText(find.widgetWithText(TextField, 'Email'), 'a@x.com');
    await tester.enterText(find.widgetWithText(TextField, 'Password'), 'password123');
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in'));
    await tester.pumpAndSettle();
    expect(api.calls, contains('login(a@x.com, password123)'));
    expect(done, 1);
  });

  testWidgets('signInShowsApiError', (tester) async {
    final api = FakeVesmoApi()..errors['login'] = [ApiException(401, 'bad_credentials', 'Wrong email or password.')];
    final c = testContainer(api);
    await pumpWith(tester, c, SignInScreen(onDone: () {}));
    await tester.enterText(find.widgetWithText(TextField, 'Email'), 'a@x.com');
    await tester.enterText(find.widgetWithText(TextField, 'Password'), 'nope-nope');
    await tester.tap(find.widgetWithText(FilledButton, 'Sign in'));
    await tester.pumpAndSettle();
    expect(find.text('Wrong email or password.'), findsOneWidget);
    expect(tester.widget<FilledButton>(find.widgetWithText(FilledButton, 'Sign in')).onPressed, isNotNull);
  });

  testWidgets('register sends name, email and password', (tester) async {
    final api = FakeVesmoApi();
    final c = testContainer(api);
    var done = 0;
    await pumpWith(tester, c, RegisterScreen(onDone: () => done++));
    await tester.enterText(find.widgetWithText(TextField, 'Name'), 'Ada');
    await tester.enterText(find.widgetWithText(TextField, 'Email'), 'ada@x.com');
    await tester.enterText(find.widgetWithText(TextField, 'Password'), 'password123');
    await tester.tap(find.widgetWithText(FilledButton, 'Create account'));
    await tester.pumpAndSettle();
    expect(api.calls, contains('register(ada@x.com)'));
    expect(done, 1);
  });

  testWidgets('verifyCodeDigitsOnly', (tester) async {
    final api = FakeVesmoApi()..signIn(Me(id: 'u1', email: 'a@x.com', name: '', emailVerified: false, balance: 0));
    final c = testContainer(api);
    await c.read(sessionProvider.notifier).signIn('a@x.com', 'password123');
    var done = 0;
    await pumpWith(tester, c, VerifyEmailScreen(onDone: () => done++));
    expect(find.textContaining('a@x.com'), findsOneWidget);
    await tester.enterText(find.byType(TextField), '12a3456789');
    await tester.pump();
    expect(tester.widget<TextField>(find.byType(TextField)).controller!.text, '123456');
    await tester.tap(find.widgetWithText(FilledButton, 'Verify'));
    await tester.pumpAndSettle();
    expect(api.calls, contains('verifyEmail(123456)'));
    expect(done, 1);
  });

  testWidgets('forgot password: email then code and new password', (tester) async {
    final api = FakeVesmoApi();
    final c = testContainer(api);
    await pumpWith(tester, c, ForgotPasswordScreen(onDone: () {}));
    await tester.enterText(find.widgetWithText(TextField, 'Email'), 'a@x.com');
    await tester.tap(find.widgetWithText(FilledButton, 'Send code'));
    await tester.pumpAndSettle();
    expect(api.calls, contains('forgotPassword(a@x.com)'));
    await tester.enterText(find.widgetWithText(TextField, '6-digit code'), '654321');
    await tester.enterText(find.widgetWithText(TextField, 'New password'), 'newpassword1');
    await tester.tap(find.widgetWithText(FilledButton, 'Set new password'));
    await tester.pumpAndSettle();
    expect(api.calls, contains('resetPassword(a@x.com, 654321)'));
  });
}
