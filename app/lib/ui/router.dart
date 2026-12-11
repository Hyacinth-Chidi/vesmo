import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import 'motion/fading_branches.dart';
import 'screens/account_screen.dart';
import 'screens/forgot_password_screen.dart';
import '../api/vesmo_api.dart';
import 'screens/help_screen.dart';
import 'screens/home_screen.dart';
import 'screens/order_screen.dart';
import 'screens/orders_screen.dart';
import 'screens/register_screen.dart';
import 'screens/service_screen.dart';
import 'screens/sign_in_screen.dart';
import 'screens/support_new_screen.dart';
import 'screens/support_thread_screen.dart';
import 'screens/verify_email_screen.dart';
import 'screens/wallet_screen.dart';
import 'shell.dart';

/// Sign-in flows return to `next` when given, otherwise to where they came from.
void _finish(BuildContext context, String? next) {
  if (next != null && next.startsWith('/')) {
    context.go(next);
  } else if (context.canPop()) {
    context.pop(true);
  } else {
    context.go('/');
  }
}

GoRouter buildRouter({String initialLocation = '/'}) => GoRouter(
      initialLocation: initialLocation,
      routes: [
        StatefulShellRoute(
          builder: (context, state, shell) => AppShell(shell: shell),
          // Tabs stay alive like an IndexedStack but cross-fade when switched.
          navigatorContainerBuilder: (context, shell, children) => FadingBranches(index: shell.currentIndex, children: children),
          branches: [
            StatefulShellBranch(routes: [GoRoute(path: '/', builder: (_, _) => const HomeScreen())]),
            StatefulShellBranch(routes: [GoRoute(path: '/orders', builder: (_, _) => const OrdersScreen())]),
            StatefulShellBranch(routes: [GoRoute(path: '/wallet', builder: (_, _) => const WalletScreen())]),
            StatefulShellBranch(routes: [GoRoute(path: '/account', builder: (_, _) => const AccountScreen())]),
          ],
        ),
        GoRoute(path: '/service/:slug', builder: (_, s) => ServiceScreen(slug: s.pathParameters['slug']!, service: s.extra is Service ? s.extra as Service : null)),
        GoRoute(path: '/order/:id', builder: (_, s) => OrderScreen(id: s.pathParameters['id']!)),
        GoRoute(path: '/help', builder: (_, _) => const HelpScreen()),
        GoRoute(path: '/help/new', builder: (_, s) => SupportNewScreen(orderId: s.uri.queryParameters['order'])),
        GoRoute(path: '/help/:id', builder: (_, s) => SupportThreadScreen(id: s.pathParameters['id']!)),
        GoRoute(
          path: '/sign-in',
          builder: (context, s) => SignInScreen(
            onDone: () => _finish(context, s.uri.queryParameters['next']),
            onRegister: () => context.pushReplacement(Uri(path: '/register', queryParameters: s.uri.queryParameters.isEmpty ? null : s.uri.queryParameters).toString()),
            onForgot: () => context.push('/forgot-password'),
          ),
        ),
        GoRoute(path: '/register', builder: (context, s) => RegisterScreen(onDone: () => context.pushReplacement('/verify-email'))),
        GoRoute(path: '/verify-email', builder: (context, s) => VerifyEmailScreen(onDone: () => _finish(context, s.uri.queryParameters['next']))),
        GoRoute(path: '/forgot-password', builder: (context, s) => ForgotPasswordScreen(onDone: () => context.pop())),
      ],
    );
