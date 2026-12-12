# PROTOTYPE: Onboarding and dashboard UX on mobile

Throwaway. Lives only on the `prototype/onboarding-ux` branch and is never merged.
It answers [Onboarding and dashboard UX on mobile](https://github.com/legendpak/foyer/issues/15).

Three variants of the whole Portal, switchable with `?variant=A|B|C`, the arrows in the yellow pill, or `←`/`→`:

| Key | Onboarding | Dashboard |
| --- | --- | --- |
| A · Card stepper | Centred card, step Progress above the title, buttons inside the card | Notices as banners, 2-column service tiles, a tile opens a Dialog |
| B · Native screens | Full-bleed, Progress bar on top, big title, primary button pinned to the bottom | Bottom Tabs (Services / Status / Help), list rows open a bottom-sheet Drawer |
| C · Checklist | Every step stays visible as a Timeline; the current one expands | Status first: one headline sentence, Notices as a Timeline, Collapsible rows |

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
