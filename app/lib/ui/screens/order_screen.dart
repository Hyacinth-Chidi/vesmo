import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../names.dart';
import '../../state/providers.dart';
import '../theme.dart';
import '../widgets/error_view.dart';
import '../widgets/form_bits.dart';
import '../widgets/sim_card.dart';

/// The number screen: watches the order until a code arrives.
class OrderScreen extends ConsumerStatefulWidget {
  const OrderScreen({super.key, required this.id});
  final String id;
  @override
  ConsumerState<OrderScreen> createState() => _OrderScreenState();
}

class _OrderScreenState extends ConsumerState<OrderScreen> {
  static const pollEvery = Duration(seconds: 3);
  Order? _order;
  Object? _error;
  Timer? _poll, _tick;
  late final AppLifecycleListener _life;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _life = AppLifecycleListener(onResume: _refresh);
    _refresh();
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && (_order?.isActive ?? false)) setState(() {});
    });
  }

  @override
  void dispose() {
    _poll?.cancel();
    _tick?.cancel();
    _life.dispose();
    super.dispose();
  }

  Future<void> _refresh() async {
    try {
      final o = await ref.read(apiProvider).order(widget.id);
      if (!mounted) return;
      setState(() {
        _order = o;
        _error = null;
      });
      _schedule();
    } catch (e) {
      if (!mounted) return;
      setState(() => _error = e);
      _schedule();
    }
  }

  void _schedule() {
    _poll?.cancel();
    if (_order == null || _order!.isActive) _poll = Timer(pollEvery, _refresh);
  }

  void _adopt(Order o) {
    setState(() => _order = o);
    _schedule();
    ref.read(sessionProvider.notifier).refreshMe().ignore();
  }

  Future<void> _act(Future<Order> Function() call) async {
    setState(() => _busy = true);
    try {
      _adopt(await call());
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text(errorText(e))));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<bool> _confirm(String title, String body, String yes) async =>
      await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(title),
          content: Text(body),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(ctx, false),
              child: const Text('Keep it'),
            ),
            FilledButton(
              style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
              onPressed: () => Navigator.pop(ctx, true),
              child: Text(yes),
            ),
          ],
        ),
      ) ??
      false;

  Future<void> _reportProblem() async {
    final note = TextEditingController();
    final send = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('Report a problem'),
        content: TextField(
          controller: note,
          maxLines: 3,
          style: ui(14),
          decoration: const InputDecoration(
            hintText: 'What went wrong? For example: the SMS was not my code.',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('Send'),
          ),
        ],
      ),
    );
    if (send != true || !mounted) return;
    final messenger = ScaffoldMessenger.of(context);
    try {
      await ref.read(apiProvider).reportProblem(widget.id, note.text.trim());
      messenger.showSnackBar(
        const SnackBar(
          content: Text(
            "Thanks — we'll look at it and refund you if the code wasn't yours.",
          ),
        ),
      );
    } catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(errorText(e))));
    }
  }

  void _copy(String text, String what) {
    Clipboard.setData(ClipboardData(text: text));
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text('$what copied'),
        duration: const Duration(seconds: 2),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final o = _order;
    return Scaffold(
      appBar: AppBar(
        title: const Text('Your number'),
        actions: [
          IconButton(
            tooltip: 'Close',
            icon: const Icon(Icons.close),
            onPressed: () => context.canPop() ? context.pop() : context.go('/'),
          ),
        ],
      ),
      body: o == null
          ? (_error != null
                ? ErrorView(error: _error!, onRetry: _refresh)
                : const Center(child: CircularProgressIndicator()))
          : _body(o),
    );
  }

  Widget _body(Order o) {
    final now = ref.read(clockProvider)();
    final left = o.expiresAt?.difference(now);
    final service = prettyName(o.service);
    final hasSms = o.sms.isNotEmpty;
    final latest = hasSms
        ? (o.sms.toList()..sort((a, b) => b.receivedAt.compareTo(a.receivedAt)))
        : const <Sms>[];
    final code = latest
        .map((s) => s.code)
        .where((c) => c.isNotEmpty)
        .firstOrNull;

    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 480),
        child: ListView(
          padding: const EdgeInsets.fromLTRB(18, 8, 18, 32),
          children: [
            SimCard(
              phone: o.phone,
              subtitle: '$service in ${prettyName(o.country)}',
              left: o.isActive ? left : null,
              onCopy: o.phone.isEmpty ? null : () => _copy(o.phone, 'Number'),
            ),
            const SizedBox(height: 22),
            ..._status(o, left, service, code, latest),
            const SizedBox(height: 18),
            ..._actions(o, hasSms, code),
          ],
        ),
      ),
    );
  }

  List<Widget> _status(
    Order o,
    Duration? left,
    String service,
    String? code,
    List<Sms> latest,
  ) {
    switch (o.status) {
      case 'REFUNDED':
        return [
          _note(
            'Refunded — ${formatCredits(o.credits)} are back in your wallet.',
            VesmoColors.success,
          ),
        ];
      case 'FAILED':
        return [
          _note(
            "This number couldn't be bought. Your vCredits were returned.",
            VesmoColors.muted,
          ),
        ];
    }
    if (latest.isEmpty) {
      if (left != null && left.isNegative) {
        return [
          _note(
            "Time's up — if no code came, your vCredits are on their way back.",
            VesmoColors.warning,
          ),
        ];
      }
      return [
        Row(
          children: [
            const SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 12),
            Text('Waiting for the code…', style: ui(16, weight: 500)),
          ],
        ),
        const SizedBox(height: 8),
        Text(
          'Use this number on $service now. The code will appear here.',
          style: ui(13, color: VesmoColors.muted),
        ),
      ];
    }
    return [
      Text('Code from $service', style: ui(13, color: VesmoColors.muted)),
      const SizedBox(height: 4),
      if (code != null) SelectableText(code, style: codeStyle(size: 40)),
      for (final s in latest)
        Padding(
          padding: const EdgeInsets.only(top: 8),
          child: Text(
            '“${s.text}”',
            style: ui(13, color: VesmoColors.muted, height: 1.45),
          ),
        ),
    ];
  }

  Widget _note(String text, Color color) =>
      Text(text, style: ui(15, weight: 500, color: color));

  List<Widget> _actions(Order o, bool hasSms, String? code) {
    final tiles = <Widget>[];
    if (o.isActive && o.canCancel) {
      tiles.add(
        OutlinedButton(
          onPressed: _busy
              ? null
              : () async {
                  if (await _confirm(
                    'Cancel this number?',
                    'Cancel this number? Your ${formatCredits(o.credits)} come back.',
                    'Cancel number',
                  )) {
                    await _act(() => ref.read(apiProvider).cancel(o.id));
                  }
                },
          child: const Text('Cancel'),
        ),
      );
    }
    if (o.isActive && !hasSms) {
      tiles.add(
        OutlinedButton(
          onPressed: _busy
              ? null
              : () async {
                  if (await _confirm(
                    'Number already used?',
                    'Tell us the app says this number is taken. Your ${formatCredits(o.credits)} come back.',
                    'Yes, refund me',
                  )) {
                    await _act(() => ref.read(apiProvider).reportUsed(o.id));
                  }
                },
          child: const Text('Number already used'),
        ),
      );
    }
    if (hasSms) {
      tiles.add(
        OutlinedButton(
          onPressed: _reportProblem,
          child: const Text('Report a problem'),
        ),
      );
    }
    if (o.isActive && hasSms) {
      tiles.add(
        OutlinedButton(
          onPressed: _busy
              ? null
              : () => _act(() => ref.read(apiProvider).done(o.id)),
          child: const Text('Done'),
        ),
      );
    }
    return [
      if (code != null) ...[
        FilledButton(
          onPressed: () => _copy(code, 'Code'),
          child: const Text('Copy code'),
        ),
        const SizedBox(height: 10),
      ],
      for (final t in tiles)
        Padding(padding: const EdgeInsets.only(bottom: 8), child: t),
    ];
  }
}
