import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../names.dart';
import '../../state/providers.dart';
import '../motion/pressable.dart';
import '../theme.dart';
import '../widgets/error_view.dart';
import '../widgets/form_bits.dart';
import '../widgets/service_avatar.dart';
import 'help_screen.dart';

/// One support conversation: the chat, the number it's about, and a reply bar.
class SupportThreadScreen extends ConsumerStatefulWidget {
  const SupportThreadScreen({super.key, required this.id});
  final String id;
  @override
  ConsumerState<SupportThreadScreen> createState() => _SupportThreadScreenState();
}

class _SupportThreadScreenState extends ConsumerState<SupportThreadScreen> {
  static const pollEvery = Duration(seconds: 15);
  final _reply = TextEditingController();
  SupportThread? _thread;
  List<SupportMessage> _messages = const [];
  Object? _error;
  bool _sending = false;
  Timer? _poll;
  late final AppLifecycleListener _life;

  @override
  void initState() {
    super.initState();
    _life = AppLifecycleListener(onResume: _load);
    _load();
    _poll = Timer.periodic(pollEvery, (_) => _load());
  }

  @override
  void dispose() {
    _poll?.cancel();
    _life.dispose();
    _reply.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final t = await ref.read(apiProvider).supportThread(widget.id);
      if (!mounted) return;
      setState(() {
        _thread = t;
        _messages = t.messages;
        _error = null;
      });
      ref.read(sessionProvider.notifier).refreshMe().ignore();
    } catch (e) {
      if (mounted && _thread == null) setState(() => _error = e);
    }
  }

  Future<void> _send() async {
    final text = _reply.text.trim();
    if (text.isEmpty || _sending) return;
    setState(() => _sending = true);
    final messenger = ScaffoldMessenger.of(context);
    try {
      final m = await ref.read(apiProvider).sendSupportMessage(widget.id, text);
      if (!mounted) return;
      _reply.clear();
      setState(() => _messages = [..._messages, m]);
    } catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(errorText(e))));
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = _thread;
    return Scaffold(
      appBar: AppBar(title: Text(t == null ? 'Support' : supportTopics[t.topic] ?? t.topic)),
      body: t == null
          ? (_error != null ? ErrorView(error: _error!, onRetry: _load) : const Center(child: CircularProgressIndicator()))
          : Column(children: [
              if (t.order != null) _linked(t.order!),
              Expanded(
                child: ListView(
                  reverse: true,
                  padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
                  children: [
                    if (t.status == 'closed')
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Text('This conversation is closed. Write to open it again.',
                            textAlign: TextAlign.center, style: ui(12.5, color: VesmoColors.faint)),
                      ),
                    for (final m in _messages.reversed) _bubble(m),
                  ],
                ),
              ),
              _bar(),
            ]),
    );
  }

  Widget _linked(SupportOrderRef o) => Padding(
        padding: const EdgeInsets.fromLTRB(14, 4, 14, 4),
        child: Pressable(scale: .97, child: Material(
          color: const Color(0xFF0D0D0D),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12), side: const BorderSide(color: Color(0xFF222222))),
          child: InkWell(
            borderRadius: BorderRadius.circular(12),
            onTap: () => context.push('/order/${o.id}'),
            child: Padding(
              padding: const EdgeInsets.all(8),
              child: Row(children: [
                ServiceAvatar(slug: o.service, name: prettyName(o.service), size: 24),
                const SizedBox(width: 10),
                Expanded(
                  child: Text('${prettyName(o.service)} in ${prettyName(o.country)}',
                      overflow: TextOverflow.ellipsis, style: ui(12.5, color: const Color(0xFFCFCFCF))),
                ),
                const Icon(Icons.chevron_right_rounded, color: VesmoColors.faint, size: 18),
              ]),
            ),
          ),
        )),
      );

  Widget _bubble(SupportMessage m) {
    final mine = !m.fromSupport;
    return Align(
      alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
      child: ConstrainedBox(
        constraints: BoxConstraints(maxWidth: MediaQuery.sizeOf(context).width * .8),
        child: Column(crossAxisAlignment: mine ? CrossAxisAlignment.end : CrossAxisAlignment.start, children: [
          Container(
            margin: const EdgeInsets.only(top: 8),
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              color: mine ? VesmoColors.text : VesmoColors.panel,
              border: mine ? null : Border.all(color: VesmoColors.line),
              borderRadius: BorderRadius.only(
                topLeft: const Radius.circular(16),
                topRight: const Radius.circular(16),
                bottomLeft: Radius.circular(mine ? 16 : 5),
                bottomRight: Radius.circular(mine ? 5 : 16),
              ),
            ),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              if (!mine) ...[
                Text('Vesmo support', style: ui(11, weight: 600, color: VesmoColors.muted)),
                const SizedBox(height: 3),
              ],
              SelectableText(m.body, style: ui(14, height: 1.45, color: mine ? Colors.black : VesmoColors.text)),
            ]),
          ),
          const SizedBox(height: 3),
          Text(formatWhen(m.at), style: ui(10.5, color: VesmoColors.faint)),
        ]),
      ),
    );
  }

  Widget _bar() => SafeArea(
        top: false,
        child: Container(
          padding: const EdgeInsets.fromLTRB(12, 10, 12, 10),
          decoration: const BoxDecoration(color: Color(0xFF0B0B0B), border: Border(top: BorderSide(color: Color(0xFF222222)))),
          child: Row(crossAxisAlignment: CrossAxisAlignment.end, children: [
            Expanded(
              child: TextField(
                key: const ValueKey('reply-field'),
                controller: _reply,
                minLines: 1,
                maxLines: 5,
                maxLength: 4000,
                style: ui(14),
                decoration: const InputDecoration(hintText: 'Write a message', counterText: ''),
              ),
            ),
            const SizedBox(width: 8),
            IconButton.filled(
              tooltip: 'Send',
              onPressed: _sending ? null : _send,
              style: IconButton.styleFrom(backgroundColor: Colors.white, foregroundColor: Colors.black),
              icon: const Icon(Icons.arrow_upward_rounded),
            ),
          ]),
        ),
      );
}
