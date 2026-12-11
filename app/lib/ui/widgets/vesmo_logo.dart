import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../theme.dart';

/// The Vesmo mark (brand/vesmo-mark.svg): a brushed-silver SIM card whose
/// chip frame holds the split V.
const vesmoMarkSvg = '''
<svg xmlns="http://www.w3.org/2000/svg" viewBox="14 14 72 72">
  <defs>
    <linearGradient id="s" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#CFCFCF"/><stop offset=".38" stop-color="#F4F4F4"/>
      <stop offset=".66" stop-color="#BDBDBD"/><stop offset="1" stop-color="#E8E8E8"/>
    </linearGradient>
  </defs>
  <path d="M31 14H58.5Q60.5 14 62 15.5L76.5 30Q78 31.5 78 33.5V77Q78 86 69 86H31Q22 86 22 77V23Q22 14 31 14Z" fill="url(#s)"/>
  <rect x="29.6" y="37" width="40.3" height="41.8" rx="7.5" fill="none" stroke="#000" stroke-width="3.6"/>
  <path d="M34.79 46.04H43.29L47.71 57.6L49.75 65.08L51.79 57.6L56.21 46.04H59.95L64.71 50.8L54.17 69.84H45.33Z" fill="#000"/>
</svg>
''';

/// The mark followed by the "vesmo" name.
class VesmoLogo extends StatelessWidget {
  const VesmoLogo({super.key, this.size = 26});
  final double size;

  @override
  Widget build(BuildContext context) => Semantics(
        label: 'Vesmo',
        excludeSemantics: true,
        child: Row(mainAxisSize: MainAxisSize.min, children: [
          SvgPicture.string(vesmoMarkSvg, width: size, height: size),
          SizedBox(width: size * 0.3),
          Text('vesmo', style: ui(size * 0.85, weight: 800, color: VesmoColors.text).copyWith(letterSpacing: -0.5)),
        ]),
      );
}
