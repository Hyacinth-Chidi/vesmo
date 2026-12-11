import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:vesmo/ui/widgets/vesmo_scroll_view.dart';

import 'fake_api.dart';
import 'test_app.dart';

List<Widget> rows() => [for (var i = 0; i < 40; i++) SizedBox(height: 60, child: Text('row $i'))];

double opacityAbove(WidgetTester t, Key key) =>
    t.widget<Opacity>(find.ancestor(of: find.byKey(key), matching: find.byType(Opacity)).first).opacity;

const large = ValueKey('large-title'), compact = ValueKey('compact-title');

void main() {
  testWidgets('largeTitleShrinksIntoBarOnScroll', (t) async {
    await pumpWith(t, testContainer(FakeVesmoApi()), Scaffold(body: VesmoScrollView(title: 'Wallet', children: rows())), motion: true);
    expect(find.byKey(compact), findsNothing, reason: 'at the top only the big title shows');
    expect(opacityAbove(t, large), 1);
    await t.drag(find.byType(CustomScrollView), const Offset(0, -300));
    await t.pumpAndSettle();
    expect(opacityAbove(t, compact), 1);
    expect(opacityAbove(t, large), 0);
  });

  testWidgets('pullDownRefreshes', (t) async {
    var refreshed = 0;
    await pumpWith(
      t,
      testContainer(FakeVesmoApi()),
      Scaffold(body: VesmoScrollView(title: 'Wallet', onRefresh: () async => refreshed++, children: rows())),
      motion: true,
    );
    await t.drag(find.text('row 0'), const Offset(0, 220));
    await t.pumpAndSettle();
    expect(refreshed, 1);
  });

  testWidgets('backButtonPops', (t) async {
    await pumpWith(
      t,
      testContainer(FakeVesmoApi()),
      Builder(
        builder: (c) => Scaffold(
          body: Center(
            child: TextButton(
              onPressed: () => Navigator.of(c).push(MaterialPageRoute<void>(
                builder: (_) => Scaffold(body: VesmoScrollView(title: 'WhatsApp', showBack: true, children: rows())),
              )),
              child: const Text('Go'),
            ),
          ),
        ),
      ),
    );
    await t.tap(find.text('Go'));
    await t.pumpAndSettle();
    expect(find.text('row 0'), findsOneWidget);
    await t.tap(find.byTooltip('Back'));
    await t.pumpAndSettle();
    expect(find.text('row 0'), findsNothing);
    expect(find.text('Go'), findsOneWidget);
  });
}
