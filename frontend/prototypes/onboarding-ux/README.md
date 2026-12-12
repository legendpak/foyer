# PROTOTYPE: Onboarding and dashboard UX on mobile

Throwaway. Lives only on the `prototype/onboarding-ux` branch and is never merged.
It answers [Onboarding and dashboard UX on mobile](https://github.com/legendpak/foyer/issues/15).

Round 2, after the maintainer's review: dark by default, onboarding is the **checklist** only, services are
links in a left Drawer sidebar, status is a Notice banner only, and the home page is media-forward.
Two home-page variants, switchable with `?variant=A|B`, the arrows in the yellow pill, or `←`/`→`:

| Key | Home page |
| --- | --- |
| A · Shelves | Notice banner, then swipeable Carousel shelves: continue watching, recently added (Movies/Shows), your requests |
| B · Stats first | Notice banner, your plays / watch time / requests for 7d·30d·All, a continue-watching card, a "new for you" poster grid, your requests |

Rejected in round 1: card stepper and native-screen onboarding; tile, tab and status-first dashboards (see git history).
Posters are generated placeholders with made-up titles.

The ⚙ in the pill opens the stub state (new or existing Member, Invite state, in-app browser, passkey) and jumps to any screen.
Everything is in memory; nothing talks to a backend. `/idp/*` is a stand-in for the identity provider's **stock** pages.

## Run

```sh
cd frontend && bun install
cd prototypes/onboarding-ux
bun run serve          # builds, then Go serves build/ on http://127.0.0.1:8787 with the split CSP
bun run serve:strict   # same, with default-src 'self' added to the header (breaks the app: shows why)
bun run csp-check      # with a server running: Chromium, Firefox, WebKit; violations + screenshots/
```

Open it on a phone on the same network by passing `-addr 0.0.0.0:8787` to the server.

## Split CSP

- **Meta (from SvelteKit, `kit.csp` hash mode):** `script-src 'self' 'sha256-<boot script>'`. The hash changes every build.
- **Header (from Go, `server/main.go`):** every other directive, listed explicitly, and **no `default-src`**.
  It includes `img-src 'self' data:` for UI SDK's `web.css` icons and
  `style-src-attr 'unsafe-hashes' 'sha256-S8qM…'` for SvelteKit's route announcer.
- `<meta property="csp-nonce">` without a nonce makes UI SDK add its CSS as constructed style sheets.
