import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/state/providers.dart';
import 'package:vesmo/ui/router.dart';
import 'package:vesmo/ui/theme.dart';

import 'fake_api.dart';

class MemoryTokenStore implements TokenStore {
  MemoryTokenStore([this.value]);
  String? value;
  final writes = <String?>[];
  @override
  Future<String?> read() async => value;
  @override
  Future<void> write(String? v) async {
    value = v;
    writes.add(v);
  }
}

ProviderContainer testContainer(FakeVesmoApi api,
        {MemoryTokenStore? store, DateTime Function()? clock, Future<bool> Function(Uri)? launcher}) =>
    ProviderContainer(overrides: [
      apiProvider.overrideWithValue(api),
      tokenStoreProvider.overrideWithValue(store ?? MemoryTokenStore()),
      if (clock != null) clockProvider.overrideWithValue(clock),
      launcherProvider.overrideWithValue(launcher ?? (_) async => true),
    ]);

/// Pumps [child] inside the app theme with the given container.
Future<void> pumpWith(WidgetTester tester, ProviderContainer c, Widget child) async {
  await tester.pumpWidget(UncontrolledProviderScope(
    container: c,
    child: MaterialApp(theme: vesmoTheme(), home: child),
  ));
  await tester.pump();
}

/// Pumps the full app (router + shell) at [location].
Future<GoRouter> pumpApp(WidgetTester tester, ProviderContainer c, {String location = '/'}) async {
  final router = buildRouter(initialLocation: location);
  await tester.pumpWidget(UncontrolledProviderScope(
    container: c,
    child: MaterialApp.router(theme: vesmoTheme(), routerConfig: router),
  ));
  await tester.pump();
  return router;
}

/// The location of the top-most screen (pushed routes included).
String currentPath(GoRouter r) {
  final c = r.routerDelegate.currentConfiguration;
  return c.matches.isEmpty ? c.uri.toString() : c.last.matchedLocation;
}
