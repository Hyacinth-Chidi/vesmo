import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'state/providers.dart';
import 'ui/app.dart';
import 'ui/onboarding/onboarding_gate.dart';
import 'ui/router.dart';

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
    return VesmoMaterialApp(
      router: _router,
      // First launch, signed out: onboarding once, above the router.
      builder: (context, child) => OnboardingGate(router: _router, child: child!),
    );
  }
}
