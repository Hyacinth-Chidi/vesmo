import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/api/vesmo_api.dart';
import 'package:vesmo/ui/motion/entrance.dart';

import 'fake_api.dart';
import 'test_app.dart';

Widget items({VoidCallback? onTap}) => EntranceGroup(
      ready: true,
      child: Column(children: [
        for (var i = 0; i < 15; i++)
          Entrance(
            index: i,
            child: i == 3
                ? TextButton(onPressed: onTap, child: const Text('i3'))
                : SizedBox(height: 30, child: Text('i$i')),
          ),
      ]),
    );

/// The opacity the entrance gives item [i] (1 when it adds none).
double shown(WidgetTester t, int i) {
  final o = find.ancestor(of: find.text('i$i'), matching: find.byType(Opacity));
  return o.evaluate().isEmpty ? 1 : t.widget<Opacity>(o.first).opacity;
}

void main() {
  testWidgets('itemsRiseInOnce', (t) async {
    late StateSetter rebuild;
    await pumpWith(
      t,
      testContainer(FakeVesmoApi()),
      Scaffold(body: StatefulBuilder(builder: (_, set) {
        rebuild = set;
        return items();
      })),
      motion: true,
    );
    expect(shown(t, 0), 0);
    await t.pump(const Duration(milliseconds: 120));
    expect(shown(t, 0), greaterThan(0));
    expect(shown(t, 5), 0);
    await t.pumpAndSettle();
    for (var i = 0; i < 15; i++) {
      expect(shown(t, i), 1, reason: 'item $i');
    }
    // A rebuild of the same screen doesn't replay it.
    rebuild(() {});
    await t.pump();
    expect(shown(t, 0), 1);
  });

  testWidgets('itemsPastElevenShowImmediately', (t) async {
    await pumpWith(t, testContainer(FakeVesmoApi()), Scaffold(body: items()), motion: true);
    expect(shown(t, 11), 1);
    expect(shown(t, 14), 1);
    await t.pumpAndSettle();
  });

  testWidgets('reducedMotionShowsAllAtOnce', (t) async {
    await pumpWith(t, testContainer(FakeVesmoApi()), Scaffold(body: items()));
    expect(shown(t, 0), 1);
  });

  testWidgets('tapsWorkDuringEntrance', (t) async {
    var taps = 0;
    await pumpWith(t, testContainer(FakeVesmoApi()), Scaffold(body: items(onTap: () => taps++)), motion: true);
    await t.tap(find.text('i3'), warnIfMissed: false);
    expect(taps, 1);
    await t.pumpAndSettle();
  });

  testWidgets('waitsUntilReady', (t) async {
    final ready = ValueNotifier(false);
    await pumpWith(
      t,
      testContainer(FakeVesmoApi()),
      Scaffold(
        body: ValueListenableBuilder<bool>(
          valueListenable: ready,
          builder: (_, r, _) => EntranceGroup(ready: r, child: const Entrance(index: 0, child: Text('i0'))),
        ),
      ),
      motion: true,
    );
    await t.pump(const Duration(seconds: 2));
    ready.value = true;
    await t.pump();
    expect(shown(t, 0), 0, reason: 'plays when the data arrives, not before');
    await t.pumpAndSettle();
    expect(shown(t, 0), 1);
  });

  testWidgets('homeRowsRiseInWhenTheListLoads', (t) async {
    final api = FakeVesmoApi()
      ..services_ = [Service(slug: 'whatsapp', name: 'WhatsApp', fromCredits: 99, inStock: true, countryCount: 38, popular: false)];
    await pumpApp(t, testContainer(api), motion: true);
    await t.pump();
    final o = find.ancestor(of: find.text('WhatsApp'), matching: find.byType(Opacity));
    expect(t.widgetList<Opacity>(o).any((w) => w.opacity < 1), isTrue, reason: 'the row is still rising in');
    await t.pumpAndSettle();
    final after = find.ancestor(of: find.text('WhatsApp'), matching: find.byType(Opacity));
    expect(t.widgetList<Opacity>(after).every((w) => w.opacity == 1), isTrue);
  });

  testWidgets('itemsKeepTheirStateWhenTheEntranceEnds', (t) async {
    _Probe.created = 0;
    await pumpWith(
      t,
      testContainer(FakeVesmoApi()),
      const Scaffold(body: EntranceGroup(ready: true, child: Entrance(index: 0, child: _Probe()))),
      motion: true,
    );
    await t.pumpAndSettle();
    expect(_Probe.created, 1, reason: 'the row is not rebuilt from scratch when its entrance ends');
  });
}

class _Probe extends StatefulWidget {
  const _Probe();
  static int created = 0;
  @override
  State<_Probe> createState() => _ProbeState();
}

class _ProbeState extends State<_Probe> {
  @override
  void initState() {
    super.initState();
    _Probe.created++;
  }

  @override
  Widget build(BuildContext context) => const Text('probe');
}
