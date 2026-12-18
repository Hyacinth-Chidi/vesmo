# Vesmo admin panel

The owner's admin web app. Next.js (App Router) built as a **static export**:
plain files in `out/`, served by nginx at `admin.vesmo.techfamz.com`. nginx also
proxies `/admin/v1/` on the same host to the Go binary, so every call is
same-origin. There is no Node process in production.

How it works inside (pages, data, sign-in):
[`docs/how-it-works/admin.md`](../docs/how-it-works/admin.md).

## Develop

Start the backend (`vesmo serve`, default `127.0.0.1:8080`), create an admin
once on the server side, then run the panel:

```sh
vesmo admin create --email you@example.com < password.txt   # 8+ characters; two-step sign-in starts off
cd admin
npm install
VESMO_API=http://127.0.0.1:8080 npm run dev                  # http://localhost:3000
```

In development Next proxies `/admin/v1/*` to `VESMO_API`.

## Test and build

```sh
npm test          # Vitest (jsdom, fetch stubbed) — also checks the static export
npm run typecheck
npm run lint
npm run build     # writes out/
```

On Windows `npm test` goes through `scripts/vitest.mjs`, which fixes the
drive-letter case Vitest needs.

## Deploy

CI builds `out/` and deploys it to `/var/www/vesmo/admin/current` on every
merge to `main`; nginx serves it with
[`deploy/nginx/vesmo-admin.conf`](../deploy/nginx/vesmo-admin.conf). See
[`deploy/README.md`](../deploy/README.md).

## Rules

- Admin accounts are created, reset and disabled only with `vesmo admin …` on the server.
  Two-step sign-in is turned on and off per admin under Settings → Security.
- All API data goes through `useApi` / `usePaged` (`lib/hooks.ts`), which run on one
  TanStack Query client (`lib/queryClient.ts`): 30 s fresh, refetch on focus, retries
  only network and server errors. Signing out, or any 401, clears the cache.
- Pages show skeletons (`components/Skeleton.tsx`) on their first load only; a
  refresh keeps the current content on screen. Motion respects reduced motion.
- The sign-in token lives in this browser tab only (sessionStorage); closing the tab signs out.
- Money is integers end to end (kobo, $0.0001, basis points, credits); see `lib/money.ts`.
