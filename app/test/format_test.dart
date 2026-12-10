import 'package:flutter_test/flutter_test.dart';
import 'package:vesmo/format.dart';
import 'package:vesmo/names.dart';

void main() {
  test('formatCredits', () {
    expect(formatCredits(1), '1 vCredit');
    expect(formatCredits(1240), '1,240 vCredits');
    expect(formatCredits(-302), '-302 vCredits');
    expect(formatSigned(500), '+V 500');
    expect(formatSigned(-1302), '-V 1,302');
  });

  test('formatNaira', () {
    expect(formatNaira(300000), '₦3,000');
    expect(formatNaira(300050), '₦3,000.50');
    expect(formatNaira(5), '₦0.05');
  });

  test('formatCountdown clamps at zero', () {
    expect(formatCountdown(const Duration(minutes: 16, seconds: 48)), '16:48');
    expect(formatCountdown(const Duration(seconds: 5)), '0:05');
    expect(formatCountdown(const Duration(seconds: -5)), '0:00');
  });

  test('formatWhen', () {
    final now = DateTime(2026, 12, 10, 18);
    expect(formatWhen(DateTime(2026, 12, 10, 14, 5), now: now), 'Today, 14:05');
    expect(
      formatWhen(DateTime(2026, 12, 9, 9, 12), now: now),
      'Yesterday, 09:12',
    );
    expect(formatWhen(DateTime(2026, 12, 1, 14, 5), now: now), '1 Dec, 14:05');
  });

  test('prettyName and formatPhone', () {
    expect(prettyName('whatsapp'), 'WhatsApp');
    expect(prettyName('england'), 'United Kingdom');
    expect(prettyName('south_africa'), 'South Africa');
    expect(prettyName('nigeria'), 'Nigeria');
    expect(formatPhone('+447700900461'), '+44 7700 900461');
    expect(formatPhone('+15550001234'), '+1 555 000 1234');
    expect(formatPhone('+2348031234567'), '+234 8031 234567');
  });
}
