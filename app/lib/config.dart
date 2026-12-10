/// API address. Release builds use the default; run against a local backend
/// with: flutter run --dart-define=VESMO_API=http://10.0.2.2:8080
const String apiBase = String.fromEnvironment('VESMO_API', defaultValue: 'https://api.vesmo.techfamz.com');

const String supportEmail = 'support@techfamz.com';
const String termsUrl = 'https://vesmo.techfamz.com/terms';
const String privacyUrl = 'https://vesmo.techfamz.com/privacy';
const String appVersion = String.fromEnvironment('APP_VERSION', defaultValue: '0.1.0');
