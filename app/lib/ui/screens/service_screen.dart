import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../../api/vesmo_api.dart';
import '../../format.dart';
import '../../state/providers.dart';
import '../motion/entrance.dart';
import '../theme.dart';
import '../widgets/vesmo_scroll_view.dart';
import '../widgets/error_view.dart';
import '../widgets/flag.dart';
import '../widgets/service_avatar.dart';
import '../widgets/v_coin.dart';
import 'confirm_sheet.dart';

class ServiceScreen extends ConsumerStatefulWidget {
  const ServiceScreen({super.key, required this.slug, this.service});
  final String slug;
  final Service? service;
  @override
  ConsumerState<ServiceScreen> createState() => _ServiceScreenState();
}

class _ServiceScreenState extends ConsumerState<ServiceScreen> {
  Service? _service;
  List<Country>? _countries;
  Object? _error;
  String _sort = 'success';
  String _query = '';
  Timer? _debounce;

  @override
  void initState() {
    super.initState();
    _service = widget.service;
    if (_service == null) _findService();
    _load();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    super.dispose();
  }

  Future<void> _findService() async {
    try {
      final list = await ref.read(apiProvider).services(q: widget.slug, limit: 20);
      final match = list.where((s) => s.slug == widget.slug).firstOrNull;
      if (mounted && match != null) setState(() => _service = match);
    } catch (_) {
      // the slug-based title is fine
    }
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final list = await ref.read(apiProvider).countries(widget.slug, sort: _sort, q: _query);
      // Out of stock last, keeping the server's order otherwise.
      final sorted = [...list.where((c) => c.inStock), ...list.where((c) => !c.inStock)];
      if (mounted) setState(() => _countries = sorted);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  void _onSearch(String q) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () {
      _query = q.trim();
      _load();
    });
  }

  Service get _svc => _service ??
      Service(slug: widget.slug, name: widget.slug.isEmpty ? '' : widget.slug[0].toUpperCase() + widget.slug.substring(1),
          fromCredits: null, inStock: true, countryCount: 0, popular: false);

  @override
  Widget build(BuildContext context) {
    final svc = _svc;
    return Scaffold(
      body: EntranceGroup(ready: _countries != null, child: VesmoScrollView(
        title: svc.name,
        titleLeading: ServiceAvatar(slug: svc.slug, name: svc.name, size: 34),
        showBack: true,
        padding: const EdgeInsets.fromLTRB(18, 8, 18, 40),
        children: [
          Text('Pick a country', style: ui(14, color: VesmoColors.muted)),
          const SizedBox(height: 10),
          TextField(
            onChanged: _onSearch,
            style: ui(14),
            decoration: const InputDecoration(hintText: 'Search countries', prefixIcon: Icon(Icons.search, size: 20, color: VesmoColors.muted)),
          ),
          const SizedBox(height: 12),
          SegmentedButton<String>(
            segments: const [
              ButtonSegment(value: 'success', label: Text('Best success')),
              ButtonSegment(value: 'price', label: Text('Lowest price')),
            ],
            selected: {_sort},
            showSelectedIcon: false,
            onSelectionChanged: (s) {
              setState(() => _sort = s.first);
              _load();
            },
          ),
          const SizedBox(height: 14),
          if (_error != null && _countries == null)
            ErrorView(error: _error!, onRetry: _load)
          else if (_countries == null)
            const Padding(padding: EdgeInsets.all(24), child: Center(child: CircularProgressIndicator()))
          else if (_countries!.isEmpty)
            Padding(padding: const EdgeInsets.all(20), child: Text('No countries match.', style: ui(14, color: VesmoColors.muted)))
          else
            Entrance(
              index: 0,
              rise: false,
              child: Panel(
                child: Column(children: [
                  for (var i = 0; i < _countries!.length; i++)
                    Entrance(
                      index: i,
                      child: Column(mainAxisSize: MainAxisSize.min, children: [
                        if (i > 0) const Divider(height: 1, color: Color(0xFF232323)),
                        _CountryRow(country: _countries![i], onTap: () => showConfirmSheet(context, service: svc, country: _countries![i])),
                      ]),
                    ),
                ]),
              ),
            ),
        ],
      )),
    );
  }
}

class _CountryRow extends StatelessWidget {
  const _CountryRow({required this.country, required this.onTap});
  final Country country;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final c = country;
    final detail = [
      if (c.prefix.isNotEmpty) c.prefix,
      if (!c.inStock) 'Out of stock' else if (c.successRate != null) '${c.successRate!.round()}% success',
    ];
    return Pressable(scale: .985, highlight: true, child: InkWell(
      onTap: c.inStock ? onTap : null,
      child: Opacity(
        opacity: c.inStock ? 1 : 0.5,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
          child: Row(children: [
            Flag(c.iso),
            const SizedBox(width: 12),
            Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(c.name, style: ui(15, weight: 500)),
              const SizedBox(height: 2),
              Row(children: [
                for (var i = 0; i < detail.length; i++) ...[
                  if (i > 0) const SizedBox(width: 10),
                  Text(detail[i], style: ui(12, color: VesmoColors.muted)),
                ],
              ]),
            ])),
            VAmount(groupDigits(c.credits), style: ui(15, weight: 500)),
          ]),
        ),
      ),
    ));
  }
}
