import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../names.dart';
import '../../state/providers.dart';
import '../theme.dart';
import '../widgets/form_bits.dart';
import 'help_screen.dart';

/// Message support: a topic, optionally the number it's about, and the message.
class SupportNewScreen extends ConsumerStatefulWidget {
  const SupportNewScreen({super.key, this.orderId});
  final String? orderId;
  @override
  ConsumerState<SupportNewScreen> createState() => _SupportNewScreenState();
}

class _SupportNewScreenState extends ConsumerState<SupportNewScreen> {
  final _body = TextEditingController();
  String? _topic;
  String? _orderId;
  List<Order> _orders = const [];
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _orderId = widget.orderId;
    if (_orderId != null) _topic = 'number';
    _body.addListener(() => setState(() {}));
    ref.read(apiProvider).orders().then((o) {
      if (mounted) setState(() => _orders = o.take(20).toList());
    }, onError: (_) {});
  }

  @override
  void dispose() {
    _body.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final t = await ref.read(apiProvider).createSupportThread(_topic!, _orderId, _body.text.trim());
      if (mounted) context.pushReplacement('/help/${t.id}');
    } catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  String _orderLabel(Order o) => '${prettyName(o.service)} in ${prettyName(o.country)}';

  @override
  Widget build(BuildContext context) {
    final ready = _topic != null && _body.text.trim().isNotEmpty && !_busy;
    final known = _orders.any((o) => o.id == _orderId);
    return Scaffold(
      appBar: AppBar(title: const Text('Message support')),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(18, 4, 18, 24),
        children: [
          Text("What's it about?", style: ui(14, weight: 600)),
          const SizedBox(height: 10),
          Wrap(spacing: 8, runSpacing: 8, children: [
            for (final e in supportTopics.entries)
              ChoiceChip(
                label: Text(e.value),
                selected: _topic == e.key,
                showCheckmark: false,
                onSelected: (_) => setState(() => _topic = e.key),
                selectedColor: Colors.white,
                backgroundColor: Colors.transparent,
                labelStyle: ui(13, weight: _topic == e.key ? 600 : 400, color: _topic == e.key ? Colors.black : const Color(0xFFCFCFCF)),
                side: BorderSide(color: _topic == e.key ? Colors.white : VesmoColors.line),
                shape: const StadiumBorder(),
              ),
          ]),
          const SizedBox(height: 20),
          Text.rich(TextSpan(children: [
            TextSpan(text: 'Which number? ', style: ui(14, weight: 600)),
            TextSpan(text: '(optional)', style: ui(13, color: VesmoColors.faint)),
          ])),
          const SizedBox(height: 10),
          DropdownButtonFormField<String?>(
            initialValue: known || _orderId == null ? _orderId : null,
            key: ValueKey('orders-${_orders.length}'),
            isExpanded: true,
            dropdownColor: VesmoColors.panel,
            decoration: const InputDecoration(hintText: 'None'),
            items: [
              DropdownMenuItem<String?>(value: null, child: Text('None', style: ui(14, color: VesmoColors.muted))),
              for (final o in _orders)
                DropdownMenuItem<String?>(
                  value: o.id,
                  child: Text('${_orderLabel(o)}  ·  ${formatWhen(o.createdAt)}', overflow: TextOverflow.ellipsis, style: ui(14)),
                ),
            ],
            selectedItemBuilder: (_) => [
              Text('None', style: ui(14, color: VesmoColors.muted)),
              for (final o in _orders) Text(_orderLabel(o), overflow: TextOverflow.ellipsis, style: ui(14)),
            ],
            onChanged: (v) => setState(() => _orderId = v),
          ),
          const SizedBox(height: 20),
          Text('Your message', style: ui(14, weight: 600)),
          const SizedBox(height: 10),
          TextField(
            key: const ValueKey('support-body'),
            controller: _body,
            minLines: 5,
            maxLines: 10,
            maxLength: 4000,
            style: ui(14.5, height: 1.45),
            decoration: const InputDecoration(hintText: 'Tell us what happened'),
          ),
          Text("We usually reply within a few hours. You'll see the reply here and get an email.",
              style: ui(12.5, color: VesmoColors.muted, height: 1.45)),
          const SizedBox(height: 16),
          ErrorLine(_error),
          Pressable(child: FilledButton(onPressed: ready ? _send : null, child: Text(_busy ? 'Sending…' : 'Send'))),
        ],
      ),
    );
  }
}
