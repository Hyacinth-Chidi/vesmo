import 'package:intl/intl.dart';

final _group = NumberFormat('#,##0', 'en_US');

/// 1 → "1 vCredit", 1240 → "1,240 vCredits".
String formatCredits(int c) => '${_group.format(c)} ${c.abs() == 1 ? 'vCredit' : 'vCredits'}';

/// 1240 → "1,240" (the number beside a V coin).
String groupDigits(int n) => _group.format(n);

/// 500 → "+V 500", -1240 → "-V 1,240" (ledger amounts).
String formatSigned(int n) => n > 0 ? '+V ${_group.format(n)}' : (n < 0 ? '-V ${_group.format(-n)}' : 'V 0');

/// 300000 → "₦3,000", 300050 → "₦3,000.50" (kobo in, no floating point).
String formatNaira(int kobo) {
  final neg = kobo < 0;
  final abs = kobo.abs();
  final whole = _group.format(abs ~/ 100);
  final frac = abs % 100;
  final s = frac == 0 ? '₦$whole' : '₦$whole.${frac.toString().padLeft(2, '0')}';
  return neg ? '-$s' : s;
}

/// Minutes:seconds, never negative: 16:48, 0:05, 0:00.
String formatCountdown(Duration d) {
  final s = d.isNegative ? 0 : d.inSeconds;
  return '${s ~/ 60}:${(s % 60).toString().padLeft(2, '0')}';
}

/// "Today, 14:05", "Yesterday, 09:12" or "1 Dec, 14:05" (local time).
String formatWhen(DateTime t, {DateTime? now}) {
  final n = now ?? DateTime.now();
  final local = t.toLocal();
  final day = DateTime(local.year, local.month, local.day);
  final today = DateTime(n.year, n.month, n.day);
  final hm = DateFormat('HH:mm').format(local);
  if (day == today) return 'Today, $hm';
  if (day == today.subtract(const Duration(days: 1))) return 'Yesterday, $hm';
  return '${DateFormat('d MMM').format(local)}, $hm';
}
