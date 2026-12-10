import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/vesmo_api.dart';
import 'providers.dart';

/// App logos, fetched once per app per session (misses too). Failed fetches
/// retry with Riverpod's default backoff.
final logoProvider = FutureProvider.family<Logo?, String>((ref, slug) => ref.read(apiProvider).logo(slug));
