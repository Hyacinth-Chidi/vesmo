import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../state/providers.dart';
import '../motion/entrance.dart';
import '../motion/gain_chip.dart';
import '../motion/rolling_number.dart';
import '../theme.dart';
import '../widgets/error_view.dart';
import '../widgets/service_avatar.dart';
import '../widgets/v_coin.dart';
import '../widgets/vesmo_logo.dart';
import '../widgets/vesmo_scroll_view.dart';

class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({super.key});
  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  List<Service>? _popular, _all, _results;
  Object? _error;
  String _query = '';
  Timer? _debounce;
  Map<String, int> _waiting = {};
  int? _gain;
  int _gainKey = 0;

  @override
  void initState() {
    super.initState();
    _load();
    _loadWaiting();
    ref.listenManual(sessionProvider, (prev, next) {
      if (prev?.signedIn != next.signedIn) _loadWaiting();
    });
  }

  @override
  void dispose() {
    _debounce?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() => _error = null);
    final api = ref.read(apiProvider);
    try {
      final r = await Future.wait([api.services(popular: true), api.services()]);
      if (mounted) {
        setState(() {
          _popular = r[0];
          _all = r[1];
        });
      }
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  Future<void> _loadWaiting() async {
    if (!ref.read(sessionProvider).signedIn) {
      if (mounted) setState(() => _waiting = {});
      return;
    }
    try {
      final active = await ref.read(apiProvider).orders(activeOnly: true);
      final m = <String, int>{};
      for (final o in active) {
        if (o.sms.isEmpty) m[o.service] = (m[o.service] ?? 0) + 1;
      }
      if (mounted) setState(() => _waiting = m);
    } catch (_) {
      // the list still works without the waiting hints
    }
  }

  void _onSearch(String q) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () async {
      final query = q.trim();
      setState(() {
        _query = query;
        _results = null;
      });
      if (query.isEmpty) return;
      try {
        final r = await ref.read(apiProvider).services(q: query);
        if (mounted && _query == query) setState(() => _results = r);
      } catch (e) {
        if (mounted) setState(() => _error = e);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(sessionProvider);
    final me = session.me;
    final hour = DateTime.now().hour;
    final greeting = hour < 12 ? 'Good morning,' : (hour < 17 ? 'Good afternoon,' : 'Good evening,');

    return Scaffold(
      body: EntranceGroup(ready: _all != null, child: VesmoScrollView(
        onRefresh: () async {
          await _load();
          await _loadWaiting();
          await ref.read(sessionProvider.notifier).refreshMe();
        },
        padding: const EdgeInsets.fromLTRB(18, 16, 18, 110),
        children: [
              Row(children: [
                if (me != null) ...[
                  CircleAvatar(radius: 19, backgroundColor: VesmoColors.line,
                      child: Text(me.name.isNotEmpty ? me.name.characters.first.toUpperCase() : me.email.characters.first.toUpperCase(), style: ui(15, weight: 600))),
                  const SizedBox(width: 10),
                  Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(greeting, style: ui(12, color: VesmoColors.muted)),
                    Text(me.name.isNotEmpty ? me.name : me.email, style: ui(17, weight: 500)),
                  ]),
                ] else
                  const VesmoLogo(),
                const Spacer(),
                if (!session.signedIn)
                  Pressable(child: OutlinedButton(
                    style: OutlinedButton.styleFrom(minimumSize: const Size(96, 40)),
                    onPressed: () => context.push('/sign-in'),
                    child: const Text('Sign in'),
                  )),
              ]),
              if (me != null) ...[
                const SizedBox(height: 20),
                Stack(clipBehavior: Clip.none, children: [
                  Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text('Your vCredits', style: ui(12, color: VesmoColors.muted)),
                    const SizedBox(height: 4),
                    Row(children: [
                      const VCoin(size: 34),
                      const SizedBox(width: 10),
                      RollingNumber(
                        me.balance,
                        key: ValueKey(me.id),
                        style: ui(40, weight: 400, height: 1.1),
                        onGain: (d) => setState(() {
                          _gain = d;
                          _gainKey++;
                        }),
                      ),
                      const SizedBox(width: 8),
                      Padding(padding: const EdgeInsets.only(top: 12), child: Text('vCredits', style: ui(20, color: VesmoColors.faint))),
                    ]),
                  ]),
                  // A top-up or refund floats a "+V 302" in the corner for a moment.
                  if (_gain != null) Positioned(right: 0, top: 0, child: GainChip(key: ValueKey(_gainKey), amount: _gain!)),
                ]),
                const SizedBox(height: 16),
                Row(children: [
                  _Tile(icon: Icons.add, label: 'Top up', onTap: () => context.go('/wallet')),
                  const SizedBox(width: 8),
                  _Tile(icon: Icons.smartphone_outlined, label: 'My numbers', onTap: () => context.go('/orders')),
                  const SizedBox(width: 8),
                  _Tile(icon: Icons.notes, label: 'History', onTap: () => context.go('/wallet')),
                ]),
              ],
              const SizedBox(height: 22),
              Text('Who needs to text you?', style: ui(me == null ? 26 : 16, weight: me == null ? 500 : 600)),
              const SizedBox(height: 10),
              TextField(
                onChanged: _onSearch,
                style: ui(14),
                decoration: const InputDecoration(hintText: 'Search apps and websites', prefixIcon: Icon(Icons.search, size: 20, color: VesmoColors.muted)),
              ),
              const SizedBox(height: 12),
              ..._lists(),
            ],
      )),
    );
  }

  List<Widget> _lists() {
    if (_error != null && _all == null) return [ErrorView(error: _error!, onRetry: _load)];
    if (_query.isNotEmpty) {
      if (_results == null) return const [Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator()))];
      if (_results!.isEmpty) return [Padding(padding: const EdgeInsets.all(20), child: Text('No apps match "$_query".', style: ui(14, color: VesmoColors.muted)))];
      return [_ServiceList(services: _results!, waiting: _waiting)];
    }
    if (_all == null) return const [Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator()))];
    final popularSlugs = {for (final s in _popular ?? const <Service>[]) s.slug};
    return [
      if (popularSlugs.isNotEmpty) ...[
        _Heading('Popular'),
        _ServiceList(services: _popular!, waiting: _waiting),
        const SizedBox(height: 18),
        _Heading('All apps'),
      ],
      _ServiceList(
        services: _all!.where((s) => !popularSlugs.contains(s.slug)).toList(),
        waiting: _waiting,
        startIndex: popularSlugs.isEmpty ? 0 : _popular!.length,
      ),
    ];
  }
}


class _Heading extends StatelessWidget {
  const _Heading(this.text);
  final String text;
  @override
  Widget build(BuildContext context) =>
      Padding(padding: const EdgeInsets.only(bottom: 8, left: 2), child: Text(text, style: ui(13, color: VesmoColors.muted)));
}

class _Tile extends StatelessWidget {
  const _Tile({required this.icon, required this.label, required this.onTap});
  final IconData icon;
  final String label;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => Expanded(
        child: Pressable(scale: .94, child: InkWell(
          borderRadius: BorderRadius.circular(16),
          onTap: onTap,
          child: Container(
            height: 66,
            decoration: BoxDecoration(color: VesmoColors.panel, borderRadius: BorderRadius.circular(16), border: Border.all(color: VesmoColors.line)),
            child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
              Icon(icon, size: 19, color: VesmoColors.text),
              const SizedBox(height: 6),
              Text(label, style: ui(12, color: const Color(0xFFCFCFCF))),
            ]),
          ),
        )),
      );
}

class _ServiceList extends StatelessWidget {
  const _ServiceList({required this.services, required this.waiting, this.startIndex = 0});
  final List<Service> services;
  final Map<String, int> waiting;

  /// Where this list's rows fall in the screen's entrance order.
  final int startIndex;

  @override
  Widget build(BuildContext context) {
    if (services.isEmpty) return const SizedBox.shrink();
    return Entrance(
      index: startIndex,
      rise: false,
      child: Panel(
        child: Column(children: [
          for (var i = 0; i < services.length; i++)
            Entrance(
              index: startIndex + i,
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                if (i > 0) const Divider(height: 1, color: Color(0xFF232323)),
                _ServiceRow(service: services[i], waiting: waiting[services[i].slug] ?? 0),
              ]),
            ),
        ]),
      ),
    );
  }
}

class _ServiceRow extends StatelessWidget {
  const _ServiceRow({required this.service, required this.waiting});
  final Service service;
  final int waiting;

  @override
  Widget build(BuildContext context) {
    final s = service;
    final sub = waiting > 0
        ? Text('$waiting waiting for a code', style: ui(12, color: VesmoColors.success))
        : Text(s.inStock ? '${s.countryCount} countries' : 'Out of stock', style: ui(12, color: VesmoColors.muted));
    return Pressable(scale: .985, highlight: true, child: InkWell(
      onTap: () => context.push('/service/${s.slug}', extra: s),
      child: Opacity(
        opacity: s.inStock ? 1 : 0.55,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 11),
          child: Row(children: [
            ServiceAvatar(slug: s.slug, name: s.name),
            const SizedBox(width: 12),
            Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(s.name, style: ui(15, weight: 500), overflow: TextOverflow.ellipsis),
              const SizedBox(height: 2),
              sub,
            ])),
            if (s.fromCredits != null)
              VAmount(groupDigits(s.fromCredits!), style: ui(14, weight: 500)),
          ]),
        ),
      ),
    ));
  }
}
