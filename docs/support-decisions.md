# Help and support — decisions

From executing [the plan](superpowers/plans/2026-12-11-support.md). Final review: self-review (no subagents, by owner rule).

## Rulings

- Task 1: Ruling: rate limit is per customer in the database (20 customer messages per hour, new conversations included) rather than per IP — mobile carriers share IPs — cost if wrong: a very chatty customer waits.
- Task 1: Ruling: emails are sent synchronously with a 15 s timeout and failures only logged (never fail the request) — volumes are low — cost if wrong: a slow mail server slows the send button.
- Task 1: Ruling: a conversation about a COMPLETED number also flags the order for review with the message as its note (same as the old Report a problem), so the Review queue keeps working — none.
- Task 1: Ruling: admin inbox returns at most 200 rows per status, no paging — cost if wrong: very old conversations need the Closed filter plus a later paging change.
- Task 2: Ruling: the open conversation polls every 15 s and on app resume; the shell refreshes the account on resume so the reply dot appears without push — cost if wrong: a reply can take up to a resume/15 s to show.
- Task 2: Ruling: "Help and support" in Account now opens the Help screen; the support email moved inside it (guests: "Or email support@techfamz.com") — the old account test was rewritten for the new behaviour.
- Task 2: Ruling: "Report a problem" on the number screen opens Message support with that number preselected and the topic "A number or code"; the backend still flags the order for review — the old dialog test was replaced.
- Task 3: Ruling: the inbox and the open conversation share one page (/support?status=&id=) so the static export needs no dynamic routes; on phones the list or the conversation shows, with a back link — none.
- Task 3: Ruling: the sidebar badge counts conversations needing a reply, refreshed on page change and every minute — cost if wrong: up to a minute's delay.

## Deferred minors

- Final: minor (deferred): the app and admin support screens were not seen on a real device or signed-in admin session (phone disconnected; dev admin creation needs your sign-in) — covered by widget tests only.
- Final: minor (deferred): no push notification for replies until Firebase is set up; customers get an email and the in-app dot.
- Final: minor (deferred): the admin inbox shows up to 100 conversations per filter, with no paging.
