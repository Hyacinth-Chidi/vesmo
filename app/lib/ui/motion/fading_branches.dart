import 'package:flutter/physics.dart';
import 'package:material_ui/material_ui.dart';

import 'springs.dart';

/// The tab screens: all kept alive like an IndexedStack, but switching
/// cross-fades the old tab out and the new one in.
class FadingBranches extends StatefulWidget {
  const FadingBranches({super.key, required this.index, required this.children});
  final int index;
  final List<Widget> children;

  @override
  State<FadingBranches> createState() => _FadingBranchesState();
}

class _FadingBranchesState extends State<FadingBranches> with SingleTickerProviderStateMixin {
  late final AnimationController _fade = AnimationController(vsync: this, value: 1);
  late int _current = widget.index;
  int? _previous;

  @override
  void didUpdateWidget(FadingBranches old) {
    super.didUpdateWidget(old);
    if (widget.index == _current) return;
    _previous = _current;
    _current = widget.index;
    if (reduceMotion(context)) {
      _previous = null;
      _fade.value = 1;
      return;
    }
    _fade.value = 0;
    _fade.animateWith(SpringSimulation(VesmoSprings.fade, 0, 1, 0, snapToEnd: true)).whenCompleteOrCancel(() {
      if (mounted) setState(() => _previous = null);
    });
  }

  @override
  void dispose() {
    _fade.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Stack(fit: StackFit.expand, children: [
        for (var i = 0; i < widget.children.length; i++)
          // Same structure for every tab in every state, so no tab ever loses its place.
          Offstage(
            key: ValueKey(i),
            offstage: i != _current && i != _previous,
            child: TickerMode(
              enabled: i == _current,
              child: IgnorePointer(
                ignoring: i != _current,
                child: FadeTransition(
                  opacity: i == _current
                      ? _fade
                      : (i == _previous ? ReverseAnimation(_fade) : kAlwaysCompleteAnimation),
                  child: widget.children[i],
                ),
              ),
            ),
          ),
      ]);
}
