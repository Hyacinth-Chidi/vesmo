import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Remembers, on this phone, that onboarding has been seen.
abstract class OnboardingStore {
  Future<bool> seen();
  Future<void> markSeen();
}

class SecureOnboardingStore implements OnboardingStore {
  static const _key = 'vesmo.onboarded';
  final _storage = const FlutterSecureStorage();

  @override
  Future<bool> seen() async => (await _storage.read(key: _key)) == '1';

  @override
  Future<void> markSeen() => _storage.write(key: _key, value: '1');
}

final onboardingStoreProvider = Provider<OnboardingStore>((ref) => SecureOnboardingStore());
