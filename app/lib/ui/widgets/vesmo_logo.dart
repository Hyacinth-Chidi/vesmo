import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../theme.dart';

/// The Vesmo mark (brand/vesmo-mark.svg): the split silver V with the SIM corner.
const vesmoMarkSvg = '''
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">
  <defs>
    <linearGradient id="s" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#CFCFCF"/><stop offset=".38" stop-color="#F4F4F4"/>
      <stop offset=".66" stop-color="#BDBDBD"/><stop offset="1" stop-color="#E8E8E8"/>
    </linearGradient>
  </defs>
  <path d="M6 16H31L44 50L50 72L56 50L69 16H80L94 30L63 86H37Z" fill="url(#s)"/>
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
