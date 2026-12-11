import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import 'theme.dart';

/// The app's MaterialApp, shared by main() and the tests so both get the
/// same theme, scrolling and transitions.
class VesmoMaterialApp extends StatelessWidget {
  const VesmoMaterialApp({super.key, required this.router, this.builder});
  final GoRouter router;
  final TransitionBuilder? builder;

  @override
  Widget build(BuildContext context) => MaterialApp.router(
        title: 'Vesmo',
        debugShowCheckedModeBanner: false,
        theme: vesmoTheme(),
        scrollBehavior: const VesmoScrollBehavior(),
        // flutter build ... --dart-define=VESMO_PERF=true shows frame timings.
        showPerformanceOverlay: const bool.fromEnvironment('VESMO_PERF'),
        routerConfig: router,
        builder: builder,
      );
}

/// iPhone scrolling everywhere: lists bounce at the ends, no Android glow.
class VesmoScrollBehavior extends MaterialScrollBehavior {
  const VesmoScrollBehavior();

  @override
  ScrollPhysics getScrollPhysics(BuildContext context) =>
      const BouncingScrollPhysics(parent: AlwaysScrollableScrollPhysics());

  @override
  Widget buildOverscrollIndicator(BuildContext context, Widget child, ScrollableDetails details) => child;
}
