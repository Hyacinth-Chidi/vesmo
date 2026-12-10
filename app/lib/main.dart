import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'state/providers.dart';
import 'ui/router.dart';
import 'ui/theme.dart';

void main() {
  runApp(const ProviderScope(child: VesmoApp()));
}

class VesmoApp extends ConsumerStatefulWidget {
  const VesmoApp({super.key});
  @override
  ConsumerState<VesmoApp> createState() => _VesmoAppState();
}

class _VesmoAppState extends ConsumerState<VesmoApp> {
  final _router = buildRouter();

  @override
  void initState() {
    super.initState();
    Future.microtask(() => ref.read(sessionProvider.notifier).restore());
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp.router(
      title: 'Vesmo',
      debugShowCheckedModeBanner: false,
      theme: vesmoTheme(),
      routerConfig: _router,
    );
  }
}
