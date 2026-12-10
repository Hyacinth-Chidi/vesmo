import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter_svg/flutter_svg.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/ui/widgets/service_avatar.dart';

import 'fake_api.dart';
import 'test_app.dart';

final png1x1 = base64Decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=');
final svg = Uint8List.fromList(utf8.encode(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48"><rect width="48" height="48" fill="#072A14"/></svg>'));

FakeVesmoApi withLogos() => FakeVesmoApi()
  ..logos_ = {
    'whatsapp': Logo(svg, isSvg: true),
    'telegram': Logo(png1x1, isSvg: false),
  };

void main() {
  testWidgets('showsSvgLogo', (tester) async {
    await pumpWith(tester, testContainer(withLogos()), const ServiceAvatar(slug: 'whatsapp', name: 'WhatsApp'));
    await tester.pump();
    expect(find.byType(SvgPicture), findsOneWidget);
    expect(find.text('W'), findsNothing);
  });

  testWidgets('showsPngLogo', (tester) async {
    await pumpWith(tester, testContainer(withLogos()), const ServiceAvatar(slug: 'telegram', name: 'Telegram'));
    await tester.pump();
    expect(find.byType(Image), findsOneWidget);
    expect(find.text('T'), findsNothing);
  });

  testWidgets('letterTileWithoutLogo', (tester) async {
    await pumpWith(tester, testContainer(withLogos()), const ServiceAvatar(slug: 'oldapp', name: 'OldApp'));
    await tester.pump();
    expect(find.text('O'), findsOneWidget);
  });

  testWidgets('missFetchedOnceAcrossRebuilds', (tester) async {
    final a = withLogos();
    final c = testContainer(a);
    await pumpWith(tester, c, const ServiceAvatar(slug: 'oldapp', name: 'OldApp'));
    await tester.pump();
    await pumpWith(tester, c, const Column(children: [
      ServiceAvatar(slug: 'oldapp', name: 'OldApp'),
      ServiceAvatar(slug: 'oldapp', name: 'OldApp', size: 28),
    ]));
    await tester.pump();
    expect(a.calls.where((x) => x == 'logo(oldapp)').length, 1);
  });
}
