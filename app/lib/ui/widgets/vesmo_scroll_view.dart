import 'package:cupertino_ui/cupertino_ui.dart' show CupertinoSliverRefreshControl;
import 'package:material_ui/material_ui.dart';

import '../motion/pressable.dart';
import '../theme.dart';

/// A screen's scrolling body, iPhone style: an optional big title that
/// shrinks into a compact top bar as you scroll, and an optional pull-to-
/// refresh spinner that grows as you pull.
class VesmoScrollView extends StatelessWidget {
  const VesmoScrollView({
    super.key,
    this.title,
    this.titleLeading,
    this.showBack = false,
    this.onRefresh,
    required this.children,
    this.padding = const EdgeInsets.fromLTRB(18, 8, 18, 110),
  });
  final String? title;
  final Widget? titleLeading;
  final bool showBack;
  final Future<void> Function()? onRefresh;
  final List<Widget> children;
  final EdgeInsets padding;

  @override
  Widget build(BuildContext context) {
    final top = MediaQuery.paddingOf(context).top;
    return CustomScrollView(slivers: [
      if (title != null)
        SliverPersistentHeader(
          pinned: true,
          delegate: _TitleHeader(title: title!, leading: titleLeading, showBack: showBack, top: top),
        )
      else
        SliverToBoxAdapter(child: SizedBox(height: top)),
      if (onRefresh != null) CupertinoSliverRefreshControl(onRefresh: onRefresh),
      SliverPadding(padding: padding, sliver: SliverList.list(children: children)),
    ]);
  }
}

class _TitleHeader extends SliverPersistentHeaderDelegate {
  _TitleHeader({required this.title, required this.leading, required this.showBack, required this.top});
  final String title;
  final Widget? leading;
  final bool showBack;
  final double top;

  static const _bar = 52.0, _big = 52.0;

  @override
  double get minExtent => top + _bar;

  @override
  double get maxExtent => top + _bar + _big;

  @override
  bool shouldRebuild(_TitleHeader old) =>
      old.title != title || old.leading != leading || old.showBack != showBack || old.top != top;

  @override
  Widget build(BuildContext context, double shrinkOffset, bool overlapsContent) {
    final t = (shrinkOffset / _big).clamp(0.0, 1.0);
    return ClipRect(
      child: ColoredBox(
        color: VesmoColors.background,
        child: Stack(children: [
          Positioned(
            left: 18,
            right: 18,
            bottom: 0,
            height: _big,
            child: Opacity(
              opacity: 1 - t,
              child: Transform.scale(
                scale: 1 - .08 * t,
                alignment: Alignment.centerLeft,
                child: Row(children: [
                  if (leading != null) ...[leading!, const SizedBox(width: 12)],
                  Flexible(
                    child: Text(title,
                        key: const ValueKey('large-title'),
                        style: ui(30, weight: 600),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis),
                  ),
                ]),
              ),
            ),
          ),
          Positioned(
            left: 0,
            right: 0,
            top: top,
            height: _bar,
            child: Stack(alignment: Alignment.center, children: [
              if (t > 0)
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 60),
                  child: Opacity(
                    opacity: (t * 1.6 - .6).clamp(0.0, 1.0),
                    child: Text(title,
                        key: const ValueKey('compact-title'),
                        style: ui(16, weight: 600),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis),
                  ),
                ),
              if (showBack)
                Positioned(
                  left: 4,
                  child: Pressable(
                    scale: .85,
                    child: IconButton(
                      tooltip: 'Back',
                      icon: const Icon(Icons.arrow_back_ios_new_rounded, size: 20, color: VesmoColors.text),
                      onPressed: () => Navigator.maybePop(context),
                    ),
                  ),
                ),
            ]),
          ),
          Positioned(
            left: 0,
            right: 0,
            bottom: 0,
            height: 1,
            child: Opacity(opacity: t, child: const ColoredBox(color: VesmoColors.line)),
          ),
        ]),
      ),
    );
  }
}
