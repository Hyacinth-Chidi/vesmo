import 'package:material_ui/material_ui.dart';

import 'ui/theme.dart';

void main() {
  runApp(const VesmoApp());
}

class VesmoApp extends StatelessWidget {
  const VesmoApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Vesmo',
      debugShowCheckedModeBanner: false,
      theme: vesmoTheme(),
      home: const Scaffold(body: Center(child: Text('Vesmo'))),
    );
  }
}
