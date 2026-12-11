import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../api/vesmo_api.dart';
import 'providers.dart';

/// Where the refresh token is kept between app launches.
abstract class TokenStore {
  Future<String?> read();
  Future<void> write(String? value);
}

class SecureTokenStore implements TokenStore {
  static const _key = 'vesmo.refresh';
  final _storage = const FlutterSecureStorage();

  @override
  Future<String?> read() async {
    try {
      return await _storage.read(key: _key);
    } catch (_) {
      return null;
    }
  }

  @override
  Future<void> write(String? value) => value == null ? _storage.delete(key: _key) : _storage.write(key: _key, value: value);
}

class SessionState {
  const SessionState({this.signedIn = false, this.me, this.restoring = false, this.notice});
  final bool signedIn;
  final Me? me;
  final bool restoring;
  final String? notice;
}

class SessionController extends Notifier<SessionState> {
  VesmoApi get _api => ref.read(apiProvider);

  @override
  SessionState build() {
    ref.read(apiProvider).onSignedOut = () {
      state = const SessionState(notice: 'You were signed out. Please sign in again.');
    };
    return const SessionState(restoring: true);
  }

  /// On launch: a stored refresh token brings the session back.
  Future<void> restore() async {
    final token = await ref.read(tokenStoreProvider).read();
    if (token == null) {
      state = const SessionState();
      return;
    }
    try {
      await _api.restore(token);
      state = SessionState(signedIn: true, me: await _api.me());
    } on ApiException catch (e) {
      // Offline: keep the token for next time; refused: forget it.
      if (e.status != 0) await ref.read(tokenStoreProvider).write(null);
      state = const SessionState();
    }
  }

  Future<void> signIn(String email, String password) async {
    await _api.login(email, password);
    state = SessionState(signedIn: true, me: await _api.me());
  }

  Future<void> register(String email, String password, String name) async {
    await _api.register(email, password, name);
    state = SessionState(signedIn: true, me: await _api.me());
  }

  Future<void> refreshMe() async {
    if (!state.signedIn) return;
    state = SessionState(signedIn: true, me: await _api.me());
  }

  Future<void> signOut() async {
    await _api.logout();
    await ref.read(tokenStoreProvider).write(null);
    state = const SessionState();
  }

  /// Deletes the account (the server anonymises it) and signs out here.
  Future<void> deleteAccount(String password) async {
    await _api.deleteAccount(password);
    await ref.read(tokenStoreProvider).write(null);
    state = const SessionState(notice: 'Your account was deleted.');
  }

  void clearNotice() {
    if (state.notice != null) state = SessionState(signedIn: state.signedIn, me: state.me);
  }
}
