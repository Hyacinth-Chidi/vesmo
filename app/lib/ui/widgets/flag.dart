import 'package:country_flags/country_flags.dart';
import 'package:material_ui/material_ui.dart';

import '../theme.dart';

/// A round country flag from its ISO code (bundled images, no network).
/// Unknown or empty codes get a neutral circle.
class Flag extends StatelessWidget {
  const Flag(this.iso, {super.key, this.size = 28});
  final String iso;
  final double size;

  @override
  Widget build(BuildContext context) {
    final code = iso.trim();
    final known = code.length >= 2 && FlagCode.fromCountryCode(code) != null;
    if (!known) {
      return Container(
        key: const ValueKey('flag-none'),
        width: size,
        height: size,
        decoration: const BoxDecoration(shape: BoxShape.circle, color: VesmoColors.raised),
        child: Icon(Icons.public, size: size * .55, color: VesmoColors.faint),
      );
    }
    return Container(
      key: ValueKey('flag-${code.toLowerCase()}'),
      width: size,
      height: size,
      foregroundDecoration: BoxDecoration(
        shape: BoxShape.circle,
        border: Border.all(color: const Color(0x1FFFFFFF)),
      ),
      child: CountryFlag.fromCountryCode(
        code,
        theme: ImageTheme(width: size, height: size, shape: const Circle()),
      ),
    );
  }
}
