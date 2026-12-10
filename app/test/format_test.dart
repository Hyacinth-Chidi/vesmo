import 'package:flutter_test/flutter_test.dart';
import 'package:vesmo/format.dart';

void main() {
  test('formatCredits', () {
    expect(formatCredits(1), '1 credit');
    expect(formatCredits(1240), '1,240 credits');
    expect(formatCredits(-302), '-302 credits');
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
    expect(formatWhen(DateTime(2026, 12, 9, 9, 12), now: now), 'Yesterday, 09:12');
    expect(formatWhen(DateTime(2026, 12, 1, 14, 5), now: now), '1 Dec, 14:05');
  });
}
