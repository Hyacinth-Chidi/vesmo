import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import 'art.dart';

/// Empty-screen illustrations (style A), each 236 × 150.

const _w = 236.0, _h = 150.0;

Widget _box(List<Widget> children) =>
    SizedBox(width: _w, height: _h, child: Stack(clipBehavior: Clip.none, children: children));

/// No numbers yet: the SIM card with two apps floating around it.
class NumbersArt extends StatelessWidget {
  const NumbersArt({super.key});
  @override
  Widget build(BuildContext context) => _box(const [
        Positioned(left: 27, top: 0, child: Glow(size: 150)),
        Positioned(left: 64, top: 12, child: Floating(tilt: -8, child: SilverMark(size: 108))),
        Positioned(left: 24, top: 84, child: Floating(phase: .25, child: BrandTile(Brand.whatsapp, size: 38))),
        Positioned(left: 152, top: 18, child: Floating(phase: .75, child: BrandTile(Brand.telegram, size: 34))),
      ]);
}

/// No payments yet: three silver V coins.
class CoinsArt extends StatelessWidget {
  const CoinsArt({super.key});
  @override
  Widget build(BuildContext context) => _box([
        const Positioned(left: 27, top: 5, child: Glow(size: 150)),
        Positioned(left: 46, top: 58, child: Transform.rotate(angle: -.21, child: const ArtCoin(size: 58))),
        const Positioned(left: 86, top: 34, child: Floating(child: ArtCoin(size: 70))),
        const Positioned(left: 146, top: 76, child: Floating(phase: .5, child: ArtCoin(size: 40))),
      ]);
}

const _bubbleSvg = '''
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 96">
  <defs>
    <linearGradient id="s" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#CFCFCF"/><stop offset=".38" stop-color="#F4F4F4"/>
      <stop offset=".66" stop-color="#BDBDBD"/><stop offset="1" stop-color="#E8E8E8"/>
    </linearGradient>
  </defs>
  <path d="M22 6H98Q114 6 114 22V56Q114 72 98 72H52L32 90V72H22Q6 72 6 56V22Q6 6 22 6Z" fill="url(#s)"/>
  <circle cx="40" cy="39" r="6" fill="#141414"/><circle cx="60" cy="39" r="6" fill="#141414"/><circle cx="80" cy="39" r="6" fill="#141414"/>
</svg>
''';

/// No conversations yet: a silver speech bubble and a dark reply.
class ChatArt extends StatelessWidget {
  const ChatArt({super.key});
  @override
  Widget build(BuildContext context) => _box([
        const Positioned(left: 27, top: 0, child: Glow(size: 150)),
        Positioned(left: 40, top: 22, child: Floating(child: SvgPicture.string(_bubbleSvg, width: 120, height: 96))),
        Positioned(
          left: 146,
          top: 84,
          child: Floating(
            phase: .75,
            child: Container(
              width: 54,
              height: 40,
              decoration: BoxDecoration(
                color: const Color(0xFF1E1E1E),
                borderRadius: const BorderRadius.only(
                  topLeft: Radius.circular(14),
                  topRight: Radius.circular(14),
                  bottomLeft: Radius.circular(14),
                  bottomRight: Radius.circular(4),
                ),
                border: Border.all(color: const Color(0xFF2E2E2E)),
              ),
            ),
          ),
        ),
      ]);
}
