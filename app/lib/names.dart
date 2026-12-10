/// Display names for 5SIM slugs found on orders (orders carry slugs only).
const _names = {
  'whatsapp': 'WhatsApp',
  'tiktok': 'TikTok',
  'openai': 'OpenAI',
  'linkedin': 'LinkedIn',
  'paypal': 'PayPal',
  'youtube': 'YouTube',
  'wechat': 'WeChat',
  'icq': 'ICQ',
  'x': 'X',
  'twitter': 'X',
  'usa': 'USA',
  'england': 'United Kingdom',
  'uk': 'United Kingdom',
  'unitedkingdom': 'United Kingdom',
  'uae': 'UAE',
  'southafrica': 'South Africa',
  'newzealand': 'New Zealand',
  'hongkong': 'Hong Kong',
  'saudiarabia': 'Saudi Arabia',
  'southkorea': 'South Korea',
  'srilanka': 'Sri Lanka',
  'ivorycoast': 'Ivory Coast',
};

/// "whatsapp" → "WhatsApp", "south_africa" → "South Africa".
String prettyName(String slug) {
  final known = _names[slug.toLowerCase()];
  if (known != null) return known;
  return slug
      .split(RegExp(r'[_\-\s]+'))
      .where((w) => w.isNotEmpty)
      .map((w) => w[0].toUpperCase() + w.substring(1))
      .join(' ');
}

const _twoDigitCodes = {
  '20',
  '27',
  '30',
  '31',
  '32',
  '33',
  '34',
  '36',
  '39',
  '40',
  '41',
  '43',
  '44',
  '45',
  '46',
  '47',
  '48',
  '49',
  '51',
  '52',
  '53',
  '54',
  '55',
  '56',
  '57',
  '58',
  '60',
  '61',
  '62',
  '63',
  '64',
  '65',
  '66',
  '81',
  '82',
  '84',
  '86',
  '90',
  '91',
  '92',
  '93',
  '94',
  '95',
  '98',
};

/// "+447700900461" → "+44 7700 900461"; "+15550001234" → "+1 555 000 1234".
String formatPhone(String raw) {
  final digits = raw.replaceAll(RegExp(r'\D'), '');
  if (digits.length < 7) return raw;
  final ccLen = (digits.startsWith('1') || digits.startsWith('7'))
      ? 1
      : (_twoDigitCodes.contains(digits.substring(0, 2)) ? 2 : 3);
  final cc = digits.substring(0, ccLen);
  final rest = digits.substring(ccLen);
  if (ccLen == 1 && rest.length == 10) {
    return '+$cc ${rest.substring(0, 3)} ${rest.substring(3, 6)} ${rest.substring(6)}';
  }
  if (rest.length <= 4) return '+$cc $rest';
  return '+$cc ${rest.substring(0, 4)} ${rest.substring(4)}';
}
