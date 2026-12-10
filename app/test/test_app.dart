import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/state/providers.dart';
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

ProviderContainer testContainer(FakeVesmoApi api, {MemoryTokenStore? store}) => ProviderContainer(overrides: [
      apiProvider.overrideWithValue(api),
      tokenStoreProvider.overrideWithValue(store ?? MemoryTokenStore()),
    ]);

/// Pumps [child] inside the app theme with the given container.
Future<void> pumpWith(WidgetTester tester, ProviderContainer c, Widget child) async {
  await tester.pumpWidget(UncontrolledProviderScope(
    container: c,
    child: MaterialApp(theme: vesmoTheme(), home: child),
  ));
  await tester.pump();
}
