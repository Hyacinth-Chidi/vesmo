// Hand-written text for the most popular apps' pages, keyed by the catalog's
// API slug. Drafted for the owner to review and edit.
//
// Rules for this file:
// - Two or three honest sentences per app, and questions specific to the app.
// - Say so when an app is known to sometimes refuse virtual numbers.
// - No delivery-time promises: Vesmo doesn't measure them.
// - A number is for one sign-up; never suggest keeping it for logins or recovery.
// Apps not listed here get the template text in components/seo/AppPageView.tsx.

export type AppContent = { intro: string[]; faq: { q: string; a: string }[] };

const REFUND = "If no code comes before the number expires, your vCredits go back to your balance automatically.";

export const APP_CONTENT: Record<string, AppContent> = {
  whatsapp: {
    intro: [
      "Use a virtual number to sign up for WhatsApp without giving out your own phone number.",
      "WhatsApp sends its six-digit code by SMS, and the code shows up on Vesmo. Once you're in, turn on two-step verification in WhatsApp so you can keep the account without the number.",
    ],
    faq: [
      {
        q: "Will WhatsApp accept a virtual number?",
        a: `Usually, yes. WhatsApp sometimes refuses numbers it recognises as virtual, or bans new accounts that break its rules. If WhatsApp refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I keep the number after verifying?",
        a: "No. The number is yours for one sign-up and expires soon after. If WhatsApp asks for an SMS code again later, you won't receive it, so set a two-step verification PIN and an email address in WhatsApp's settings.",
      },
      {
        q: "Which country is best for WhatsApp?",
        a: `Any country in the list can work. Prices and stock differ by country, and the list is sorted cheapest first. ${REFUND}`,
      },
    ],
  },
  telegram: {
    intro: [
      "Sign up for Telegram with a virtual number and keep your own phone number private.",
      "Telegram texts a login code to the number, and you copy it from Vesmo. Add a cloud password and a recovery email in Telegram afterwards, because the number won't receive codes later.",
    ],
    faq: [
      {
        q: "Will Telegram accept a virtual number?",
        a: `Most of the time. Telegram sometimes asks for extra checks or limits new accounts. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "How do I keep my Telegram account?",
        a: "Turn on two-step verification with a password and a recovery email straight after signing up. Telegram then sends new login codes to your open Telegram sessions instead of only by SMS.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  google: {
    intro: [
      "Get a virtual number for Google account verification, for Gmail, YouTube or Google Play.",
      `Google sometimes answers "This phone number cannot be used for verification". If that happens before a code arrives, cancel the number for a refund and try another country.`,
    ],
    faq: [
      {
        q: "Why does Google refuse some numbers?",
        a: "Google limits how many accounts one number can verify and sometimes refuses numbers it sees often. Another country often works. Cancel a refused number before a code arrives and your vCredits come back.",
      },
      {
        q: "Can I use the number to recover my Google account later?",
        a: "No. The number is for one verification and expires soon after. Add your own recovery email or phone in your Google account settings.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  facebook: {
    intro: [
      "Verify a Facebook account with a virtual number instead of your personal one.",
      "Facebook texts a confirmation code to the number and you copy it from Vesmo. Facebook sometimes asks new accounts for extra checks, such as a photo, which a phone number can't answer.",
    ],
    faq: [
      {
        q: "Will Facebook accept a virtual number?",
        a: `Usually. Facebook sometimes refuses numbers or restricts new accounts it finds suspicious. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I log in with the number later?",
        a: "No. The number expires after this verification. Add your own email address and turn on two-factor authentication with an authenticator app in Facebook's settings.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  instagram: {
    intro: [
      "Create or verify an Instagram account with a virtual number and keep your own number off it.",
      "Instagram texts a six-digit code that shows up on Vesmo. Like other Meta apps, Instagram sometimes asks new accounts for extra checks.",
    ],
    faq: [
      {
        q: "Will Instagram accept a virtual number?",
        a: `Usually. Instagram sometimes refuses numbers or asks for more checks. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "How do I keep access to the account?",
        a: "Add your own email address and turn on two-factor authentication with an authenticator app. The virtual number won't receive codes after it expires.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  tiktok: {
    intro: [
      "Sign up for TikTok with a virtual number so your personal number stays private.",
      "TikTok sends a verification code by SMS, and you copy it from Vesmo. Add an email address to the account afterwards so you can log in without the number.",
    ],
    faq: [
      {
        q: "Will TikTok accept a virtual number?",
        a: `Most of the time. TikTok sometimes limits how many accounts a number can create. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I use the number again for another TikTok account?",
        a: "No. Each number is for one sign-up and expires soon after. Get a new number for each account.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  openai: {
    intro: [
      "Get a virtual number for OpenAI phone verification, used by ChatGPT and the OpenAI platform when they ask for one.",
      "OpenAI texts a code to the number and you copy it from Vesmo. OpenAI sometimes refuses some kinds of numbers, and when it does, another country often works.",
    ],
    faq: [
      {
        q: "Will OpenAI accept a virtual number?",
        a: `Often, but not always: OpenAI refuses some numbers and limits how many accounts one number can verify. If it refuses the number before a code arrives, cancel it and your vCredits come back.`,
      },
      {
        q: "Which country should I choose for ChatGPT?",
        a: "Choose a country where OpenAI's services are available. Prices and stock differ by country, and the list is sorted cheapest first.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  twitter: {
    intro: [
      "Verify an X (Twitter) account with a virtual number instead of your own.",
      "X texts a code to the number, and the code shows up on Vesmo. Turn on two-factor authentication with an authenticator app afterwards, because the number expires.",
    ],
    faq: [
      {
        q: "Will X accept a virtual number?",
        a: `Usually. X sometimes refuses numbers or locks new accounts for more checks. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I use the number for login codes later?",
        a: "No. Use an authenticator app for two-factor authentication on X: SMS codes won't reach an expired number.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  discord: {
    intro: [
      "Some Discord servers ask members to verify a phone number. A virtual number lets you do that without sharing your own.",
      "Discord texts a code that shows up on Vesmo. Discord sometimes refuses numbers that have been used on other accounts, so another country can help.",
    ],
    faq: [
      {
        q: "Why did Discord say the number can't be used?",
        a: "Discord refuses some numbers, for example ones already linked to another account. Cancel the number before a code arrives for a refund, then try another country.",
      },
      {
        q: "Can I remove the number from Discord later?",
        a: "Discord lets you remove a phone number in your account settings, but some servers then ask you to verify again. You'd need a new number for that.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  microsoft: {
    intro: [
      "Verify a Microsoft account, for Outlook, Teams or Xbox, with a virtual number.",
      "Microsoft texts a code to the number and you copy it from Vesmo. Add your own recovery email afterwards, since the number expires.",
    ],
    faq: [
      {
        q: "Will Microsoft accept a virtual number?",
        a: `Usually. Microsoft limits how often one number can verify accounts. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I use the number for account recovery?",
        a: "No. The number is for one verification. Add a recovery email or an authenticator app in your Microsoft account's security settings.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  amazon: {
    intro: [
      "Verify an Amazon account with a virtual number to keep your own number private.",
      "Amazon texts a one-time password that shows up on Vesmo. For a shopping account you'll use for a long time, set up an authenticator app too, because the number won't receive codes later.",
    ],
    faq: [
      {
        q: "Will Amazon accept a virtual number?",
        a: `Usually. If Amazon refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Should I use a virtual number for a long-term Amazon account?",
        a: "Only with an authenticator app or another way to sign in set up. Amazon may ask for an SMS code again later, and an expired number can't receive it.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  snapchat: {
    intro: [
      "Sign up for Snapchat with a virtual number and keep your own number private.",
      "Snapchat texts a verification code, and you copy it from Vesmo. Add an email address to the account so you can recover it later.",
    ],
    faq: [
      {
        q: "Will Snapchat accept a virtual number?",
        a: `Usually. Snapchat sometimes refuses numbers it recognises as virtual. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      { q: "Can I keep the number?", a: "No. Each number is for one sign-up and expires soon after." },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  linkedin: {
    intro: [
      "Verify a LinkedIn account with a virtual number instead of your personal one.",
      "LinkedIn texts a code that shows up on Vesmo. Keep your own email on the account, because LinkedIn uses it to sign you in and the number expires.",
    ],
    faq: [
      {
        q: "Will LinkedIn accept a virtual number?",
        a: `Usually. LinkedIn sometimes asks new accounts for extra checks. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I use the number for two-step verification?",
        a: "No. Use an authenticator app for LinkedIn's two-step verification instead: the virtual number expires.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  uber: {
    intro: [
      "Sign up for Uber with a virtual number for the one-time code.",
      "Uber texts a four-digit code that shows up on Vesmo. Drivers and couriers contact you through the number on your account, so change it to a number you can reach before you take a trip.",
    ],
    faq: [
      {
        q: "Will Uber accept a virtual number?",
        a: `Usually. If Uber refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can drivers call me on the virtual number?",
        a: "No. The number only receives the sign-up code and expires soon after. Put a number you can answer on your Uber account before booking.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  paypal: {
    intro: [
      "Verify a PayPal account with a virtual number for the sign-up code.",
      "PayPal is a money account, so think twice: PayPal may text a code again to confirm payments or recover your account, and an expired number can't receive it. Add your own phone or an authenticator app as soon as you can.",
    ],
    faq: [
      {
        q: "Will PayPal accept a virtual number?",
        a: `Sometimes. PayPal refuses many numbers it recognises as virtual. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Is a virtual number safe for PayPal?",
        a: "For the first code, yes. For an account that holds money, keep a phone number you control on it, so you can confirm payments and recover the account later.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  viber: {
    intro: [
      "Sign up for Viber with a virtual number and keep your own number private.",
      "Viber sends its activation code by SMS, or sometimes by a call, and only SMS codes show up on Vesmo. Choose to get the code by SMS when Viber asks.",
    ],
    faq: [
      {
        q: "Viber wants to call me. What do I do?",
        a: "Vesmo numbers receive SMS, not calls. Choose the SMS option in Viber. If no code comes before the number expires, your vCredits come back.",
      },
      { q: "Can I keep the number?", a: "No. Each number is for one sign-up and expires soon after." },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  wechat: {
    intro: [
      "Get a virtual number for WeChat sign-up and receive the SMS code online.",
      "WeChat sometimes asks a new account to be confirmed by an existing WeChat user, by scanning a QR code. A phone number can't do that step for you.",
    ],
    faq: [
      {
        q: "Will WeChat accept a virtual number?",
        a: `Sometimes. WeChat refuses some numbers and often asks for a friend's confirmation on new accounts. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      { q: "Can I keep the number?", a: "No. Each number is for one sign-up and expires soon after. Link your own email in WeChat's settings." },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  tinder: {
    intro: [
      "Verify a Tinder account with a virtual number to keep your personal number private.",
      "Tinder texts a code that shows up on Vesmo. Tinder may ask for the code again when you log in on a new phone, so link an email or another sign-in method.",
    ],
    faq: [
      {
        q: "Will Tinder accept a virtual number?",
        a: `Usually. Tinder sometimes refuses numbers it recognises as virtual. If it refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can I log in again later with the number?",
        a: "No. The number expires after this sign-up. Link an email address or another sign-in method to your Tinder account.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  apple: {
    intro: [
      "Get a virtual number for the SMS code Apple sends when you create an Apple Account.",
      "Don't keep a virtual number as your trusted phone number: Apple sends two-factor codes to it, and an expired number can't receive them. Add your own trusted number or device straight after.",
    ],
    faq: [
      {
        q: "Will Apple accept a virtual number?",
        a: `Usually. If Apple refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "Can the virtual number be my trusted phone number?",
        a: "It shouldn't be. Apple uses your trusted number to sign you in and recover the account. Replace it with a number you keep.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
  signal: {
    intro: [
      "Register Signal with a virtual number and keep your own number private from the people you message.",
      "Signal texts a registration code that shows up on Vesmo. Set a Signal PIN and turn on registration lock straight after, so nobody else can register the number later.",
    ],
    faq: [
      {
        q: "Will Signal accept a virtual number?",
        a: `Usually. If Signal refuses the number before a code arrives, choose "Number already used" and your vCredits come back.`,
      },
      {
        q: "What happens when the number expires?",
        a: "Your Signal account keeps working on your phone. You won't be able to re-register it on a new phone with an SMS code, so keep your PIN and back up your messages.",
      },
      { q: "What if the code never comes?", a: REFUND },
    ],
  },
};
