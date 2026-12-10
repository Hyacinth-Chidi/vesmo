/** Site-wide settings. The Play Store URL is set at build time once the listing exists. */
export const site = {
  operator: "Techfamz",
  supportEmail: "support@techfamz.com",
  playUrl: process.env.NEXT_PUBLIC_PLAY_URL || undefined,
};
