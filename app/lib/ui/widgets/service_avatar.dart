import 'package:material_ui/material_ui.dart';

/// A rounded tile with the service's initial, tinted by a colour picked from its slug.
class ServiceAvatar extends StatelessWidget {
  const ServiceAvatar({super.key, required this.slug, required this.name, this.size = 36});
  final String slug, name;
  final double size;

  static const _known = {'whatsapp': 0, 'telegram': 1, 'google': 2, 'facebook': 1, 'instagram': 3, 'tiktok': 5, 'openai': 5};
  static const _palette = [
    (Color(0xFF12382A), Color(0xFF3DD68C)),
    (Color(0xFF11293D), Color(0xFF6CB6FF)),
    (Color(0xFF3A1A18), Color(0xFFFF8A80)),
    (Color(0xFF2A1F3D), Color(0xFFB69CFF)),
    (Color(0xFF3A2E12), Color(0xFFF5C451)),
    (Color(0xFF0F3333), Color(0xFF5EE0D1)),
  ];

  @override
  Widget build(BuildContext context) {
    final i = _known[slug] ?? slug.codeUnits.fold<int>(0, (a, c) => (a * 31 + c) & 0x7fffffff) % _palette.length;
    final (bg, fg) = _palette[i];
    final initial = name.isEmpty ? '?' : name.characters.first.toUpperCase();
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(color: bg, borderRadius: BorderRadius.circular(size * 0.32)),
      child: Text(initial, style: TextStyle(color: fg, fontWeight: FontWeight.w700, fontSize: size * 0.42, fontFamily: 'HankenGrotesk')),
    );
  }
}
