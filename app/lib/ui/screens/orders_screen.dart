import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../names.dart';
import '../../state/providers.dart';
import '../motion/entrance.dart';
import '../art/empty_art.dart';
import '../widgets/empty_state.dart';
import '../theme.dart';
import '../widgets/vesmo_scroll_view.dart';
import '../widgets/error_view.dart';
import '../widgets/service_avatar.dart';

/// Status of an order in plain words.
String orderStatusText(Order o) => switch (o.status) {
      'PENDING' => 'Getting your number',
      'ACTIVE' => o.sms.isEmpty ? 'Waiting for code' : 'Code received',
      'COMPLETED' => 'Code received',
      'REFUNDED' => 'Refunded',
      'FAILED' => 'Failed',
      _ => prettyName(o.status.toLowerCase()),
    };

/// The Orders tab: numbers waiting for a code, then everything bought before.
class OrdersScreen extends ConsumerStatefulWidget {
  const OrdersScreen({super.key});
  @override
  ConsumerState<OrdersScreen> createState() => _OrdersScreenState();
}

class _OrdersScreenState extends ConsumerState<OrdersScreen> {
  List<Order>? _active, _history;
  Object? _error;
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    if (ref.read(sessionProvider).signedIn) _load();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && (_active?.isNotEmpty ?? false)) setState(() {});
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    final api = ref.read(apiProvider);
    try {
      final (active, all) = await (api.orders(activeOnly: true), api.orders()).wait;
      if (!mounted) return;
      setState(() {
        _active = active;
        _history = all.where((o) => !o.isActive).take(50).toList();
        _error = null;
      });
    } on ParallelWaitError<(List<Order>?, List<Order>?), (AsyncError?, AsyncError?)> catch (e) {
      if (mounted) setState(() => _error = e.errors.$1?.error ?? e.errors.$2?.error ?? e);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(sessionProvider.select((s) => s.signedIn), (was, now) {
      if (now && was != true) {
        _load();
      } else if (!now) {
        setState(() => _active = _history = null);
      }
    });
    final signedIn = ref.watch(sessionProvider.select((s) => s.signedIn));
    return Scaffold(
      body: EntranceGroup(ready: _history != null, child: !signedIn ? _guest(context) : _signedIn()),
    );
  }

  Widget _guest(BuildContext context) => VesmoScrollView(
        title: 'My numbers',
        children: [
          Padding(
          padding: const EdgeInsets.fromLTRB(14, 48, 14, 0),
          child: Column(mainAxisSize: MainAxisSize.min, children: [
            const NumbersArt(),
            const SizedBox(height: 12),
            Text('Sign in to see your numbers', style: ui(18, weight: 600), textAlign: TextAlign.center),
            const SizedBox(height: 8),
            Text('Numbers you buy and their codes show up here.',
                style: ui(14, color: VesmoColors.muted), textAlign: TextAlign.center),
            const SizedBox(height: 20),
            Pressable(child: FilledButton(onPressed: () => context.push('/sign-in?next=/orders'), child: const Text('Sign in'))),
          ]),
        ),
        ],
      );

  Widget _signedIn() {
    if (_history == null) {
      return VesmoScrollView(title: 'My numbers', children: [
        Padding(
          padding: const EdgeInsets.only(top: 40),
          child: _error != null ? ErrorView(error: _error!, onRetry: _load) : const Center(child: CircularProgressIndicator()),
        ),
      ]);
    }
    final now = ref.read(clockProvider)();
    final active = _active ?? const <Order>[];
    final history = _history!;
    return VesmoScrollView(
      title: 'My numbers',
      onRefresh: _load,
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 120),
      children: [
          if (active.isNotEmpty) ...[
            _heading('Active'),
            Entrance(
              index: 0,
              rise: false,
              child: Panel(child: Column(children: [
                for (var i = 0; i < active.length; i++) Entrance(index: i, child: _row(active[i], now)),
              ])),
            ),
            const SizedBox(height: 22),
          ],
          if (active.isEmpty && history.isEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 36),
              child: EmptyState(
                art: const NumbersArt(),
                title: 'No numbers yet',
                body: 'Numbers you get show up here, with their codes.',
                action: Pressable(child: FilledButton(onPressed: () => context.go('/'), child: const Text('Get a number'))),
              ),
            )
          else ...[
          _heading('History'),
          if (history.isEmpty)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 24),
              child: Text('Nothing finished yet.', style: ui(14, color: VesmoColors.muted)),
            )
          else
            Entrance(
              index: active.length,
              rise: false,
              child: Panel(child: Column(children: [
                for (var i = 0; i < history.length; i++) Entrance(index: active.length + i, child: _row(history[i], now)),
              ])),
            ),
          ],
      ],
    );
  }

  Widget _heading(String text) => Padding(
        padding: const EdgeInsets.fromLTRB(4, 8, 4, 10),
        child: Text(text, style: ui(15, weight: 600)),
      );

  Widget _row(Order o, DateTime now) {
    final service = prettyName(o.service);
    final code = o.firstCode;
    final Color statusColor = switch (o.status) {
      'REFUNDED' => VesmoColors.success,
      'FAILED' => VesmoColors.danger,
      _ => VesmoColors.muted,
    };
    final Widget trailing;
    if (o.isActive && o.sms.isEmpty && o.expiresAt != null) {
      trailing = Text(formatCountdown(o.expiresAt!.difference(now)), style: numberStyle(16));
    } else if (code != null) {
      trailing = Text(code, style: numberStyle(16));
    } else {
      trailing = const SizedBox.shrink();
    }
    return Pressable(scale: .985, highlight: true, child: InkWell(
      onTap: () => context.push('/order/${o.id}'),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Row(children: [
          ServiceAvatar(slug: o.service, name: service),
          const SizedBox(width: 12),
          Expanded(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Flexible(child: Text(service, style: ui(15, weight: 600), overflow: TextOverflow.ellipsis)),
                const SizedBox(width: 6),
                Flexible(
                  child: Text(prettyName(o.country),
                      style: ui(13, color: VesmoColors.muted), overflow: TextOverflow.ellipsis),
                ),
              ]),
              if (o.phone.isNotEmpty) ...[
                const SizedBox(height: 2),
                Text(formatPhone(o.phone), style: ui(13, color: VesmoColors.muted)),
              ],
              const SizedBox(height: 2),
              Wrap(spacing: 8, children: [
                Text(orderStatusText(o), style: ui(12, weight: 500, color: statusColor)),
                if (!o.isActive) Text(formatWhen(o.createdAt, now: now), style: ui(12, color: VesmoColors.faint)),
              ]),
            ]),
          ),
          const SizedBox(width: 8),
          trailing,
        ]),
      ),
    ));
  }
}
