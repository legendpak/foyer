# Frontend stack options

Research for issue #6, 2026-12-11. Weighs three stacks for Foyer's frontend: **plain Svelte 5 + Vite**, **SvelteKit with `adapter-static`**, and **React 19 + Vite with shadcn/ui**. Sources are primary: official docs, repos and source, release notes, the npm registry. Most behaviour claims come from reading source and published tarballs. **Nothing was built or tested in a browser**; items marked *(unverified)* need a quick test. The decision belongs to the maintainer.

## Constraints

| # | Constraint |
|---|---|
| C1 | Static build served by a Go binary. No Node server in production. |
| C2 | Two apps (**Portal**, public; **Admin**, private) in one pnpm workspace with a shared component package. Public visitors never receive admin code. |
| C3 | Mobile-first, installable PWA. |
| C4 | Strict CSP: no inline scripts, ideally no inline styles. |
| C5 | HttpOnly cookie sessions with CSRF protection. |
| C6 | A polished shadcn-style component system. Tracearr is the visual reference. |
| C7 | A later AI chat UI on Vercel AI SDK UI, against a Go backend speaking the UI message stream protocol. |

## TL;DR

- **Plain Svelte 5 + Vite fits best**, and matches the maintainer's lean: two Vite apps, a shared `packages/ui` on shadcn-svelte and bits-ui, vite-plugin-pwa, and a separately chosen router.
  - Vite emits no inline scripts in production.
  - Svelte 5 applies dynamic styles through CSSOM, which CSP allows; transitions use the Web Animations API.
  - bits-ui fixed its scroll lock for CSP in 2.19.3. shadcn-svelte covers 62 of shadcn/ui's 64 components.
  - It has the same 21 AI Elements patterns as React.
- **SvelteKit + adapter-static is the weakest fit for C4.** It always emits an inline boot `<script>` (Kit 3.5.2, every `bundleStrategy`), which also registers the service worker. Strict only with a hash that changes every build, so Go's CSP header must be regenerated per build.
- **React + Vite + shadcn/ui is the lower-risk alternative.** It is exactly Tracearr's stack, has a far larger ecosystem (`@ai-sdk/react` has about 42× the downloads of `@ai-sdk/svelte`), and new AI SDK features land there first. CSP cost: Radix Dialog's scroll lock, sonner and vaul inject `<style>` tags. Use the Base UI base with `CSPProvider` and a toast that doesn't inject styles.
- **Shared problems:** shadcn's `ChartStyle` injects a dynamic `<style>` in both stacks and must be replaced. Bus factor is about 1 for both shadcn/ui and bits-ui.

## 1. The visual reference: Tracearr

Tracearr ([repo](https://github.com/connorgallopo/Tracearr), v3.3.0, 2026-11-28, AGPL-3.0):

- **Framework:** React 19 + Vite 8, a client-only SPA; React Router 8 in data mode ([package.json](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/web/package.json), [App.tsx](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/web/src/App.tsx), [vite.config.ts](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/web/vite.config.ts)).
- **UI:** stock **shadcn/ui, `new-york` style, `neutral` base colour**, on Radix, Tailwind v4 configured in CSS plus `tw-animate-css`, sonner toasts ([components.json](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/web/components.json), [globals.css](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/web/src/styles/globals.css)).
- **Charts and maps:** Highcharts and MapLibre GL.
- **Workspace:** pnpm + Turborepo, `apps/web`, `apps/server`, `packages/*` ([pnpm-workspace.yaml](https://github.com/connorgallopo/Tracearr/blob/HEAD/pnpm-workspace.yaml), [turbo.json](https://github.com/connorgallopo/Tracearr/blob/HEAD/turbo.json)).
- **PWA:** a manifest only, no service worker ([site.webmanifest](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/web/public/site.webmanifest)).
- **CSP:** none; Helmet with `contentSecurityPolicy: false` ([apps/server/src/index.ts](https://github.com/connorgallopo/Tracearr/blob/HEAD/apps/server/src/index.ts)).

The look to match is stock shadcn new-york/neutral on Tailwind v4; shadcn-svelte ports the same styles. Tracearr is no guide for strict CSP or offline PWA behaviour.

## 2. Current versions (npm registry, 2026-12-11)

| Package | Latest | Published |
|---|---|---|
| svelte | 5.60.2 | 2026-12-04 |
| @sveltejs/kit | 3.5.2 (3.0.0 on 2026-10-01) | 2026-12-08 |
| @sveltejs/adapter-static | 4.0.1 | 2026-10-29 |
| @sveltejs/vite-plugin-svelte | 7.3.3 | 2026-12-03 |
| vite | 8.4.2 | 2026-12-08 |
| react / react-dom | 19.3.1 | 2026-10-14 |
| @vitejs/plugin-react | 6.3.1 | 2026-12-02 |
| react-router | 8.5.4 | 2026-12-09 |
| @tanstack/react-router | 1.171.0 | 2026-12-05 |
| tailwindcss | 4.3.5 | 2026-11-06 |
| shadcn (CLI) | 4.24.1 | 2026-12-04 |
| shadcn-svelte (CLI) | 1.8.2 | 2026-11-25 |
| bits-ui | 2.24.1 | 2026-12-11 |
| @base-ui/react | 1.9.0 | 2026-10-09 |
| vite-plugin-pwa | 2.0.0 | 2026-10-03 |
| @vite-pwa/sveltekit | 2.0.6 (2.0.0 rewrite on 2026-11-01) | 2026-12-01 |
| ai | 7.1.4 (v7.0.0 on 2026-06-25) | 2026-12-09 |
| @ai-sdk/react | 4.0.200 | 2026-12-10 |
| @ai-sdk/svelte | 5.0.194 | 2026-12-09 |

Source for each: `https://registry.npmjs.org/<package>`.

## 3. Component systems

| | shadcn/ui (React) | shadcn-svelte + bits-ui |
|---|---|---|
| Stars | 130.5k ([API](https://api.github.com/repos/shadcn-ui/ui)) | 9.3k / 3.7k ([API](https://api.github.com/repos/huntabyte/shadcn-svelte), [API](https://api.github.com/repos/huntabyte/bits-ui)) |
| Commits, last 90 days | 100+ | 68 / 100+ |
| Bus factor | About 1: shadcn 1,442 commits, next human 21 ([contributors](https://api.github.com/repos/shadcn-ui/ui/contributors)) | bits-ui about 1 (1,035 vs 25); shadcn-svelte now mostly two others. Each satellite library has one npm maintainer |
| Tailwind v4 | Yes, since early 2025 ([docs](https://github.com/shadcn-ui/ui/blob/main/apps/v4/content/docs/(root)/tailwind-v4.mdx)) | Yes, since 2025-05-01 ([changelog](https://github.com/huntabyte/shadcn-svelte/blob/HEAD/docs/content/changelog/2025-05-tailwind-v4.md)) |
| Framework version | React 19 | Svelte 5 only (bits-ui needs `svelte ^5.33`) |
| Primitives | **Base UI (default since 2026-07-02)**, Radix, or React Aria ([changelog](https://github.com/shadcn-ui/ui/blob/main/apps/v4/content/docs/changelog/2026-07-base-ui-default.mdx), [React Aria](https://github.com/shadcn-ui/ui/blob/main/apps/v4/content/docs/changelog/2026-07-react-aria.mdx)) | bits-ui only |
| Components | 64 in the Radix base ([tree](https://github.com/shadcn-ui/ui/tree/main/apps/v4/registry/bases/radix/ui)) | 62 ([tree](https://github.com/huntabyte/shadcn-svelte/tree/HEAD/docs/src/lib/registry/ui)); no `combobox` (Popover + Command instead) or RTL `direction`; adds `range-calendar` |
| Charts | Recharts | LayerChart |
| Toasts / drawer | sonner / vaul (README says "unmaintained", [vaul](https://github.com/emilkowalski/vaul)) | svelte-sonner (active) / **vaul-svelte `1.0.0-next.7`, untouched since 2025-03** ([npm](https://registry.npmjs.org/vaul-svelte)) |
| Forms | react-hook-form / TanStack Form | Formsnap + Superforms (Kit-oriented), TanStack Form, Formisch |
| Monorepo | Official `init --monorepo` with a Vite template ([docs](https://ui.shadcn.com/docs/monorepo)) | Custom registries; no documented monorepo template *(unverified)* |
| AI chat patterns | AI Elements in shadcn/ui, 21 patterns ([docs](https://ui.shadcn.com/docs/ai-elements)) | The same 21, shipped 2026-10-14 ([docs](https://www.shadcn-svelte.com/docs/ai-elements)) |

Alternatives: **Melt UI** is near dormant ([repo](https://github.com/melt-ui/next-gen)). **Ark UI Svelte** 5.25.4 is active and Chakra-backed ([repo](https://github.com/chakra-ui/ark)): a fallback primitive layer if bits-ui stalls.

**Takeaway:** shadcn/ui has more choice, users and first-party monorepo scaffolding. shadcn-svelte has near-complete parity, including AI components, but fewer people; its drawer is the weakest piece.

## 4. Strict CSP (C4)

### 4.1 Inline scripts

| Stack | Inline `<script>` in production HTML? | Source |
|---|---|---|
| Plain Vite (Svelte or React) | **No.** External module entry, bundled preload polyfill, lazy CSS as `<link>`. `script-src 'self'` works | [features](https://vite.dev/guide/features), [modulePreloadPolyfill.ts](https://github.com/vitejs/vite/tree/main/packages/vite/src/node/plugins/modulePreloadPolyfill.ts), [importAnalysisBuild.ts](https://github.com/vitejs/vite/blob/main/packages/vite/src/node/plugins/importAnalysisBuild.ts) |
| SvelteKit + adapter-static | **Yes, always**, under every `bundleStrategy`; it also registers the service worker. Open since 2021 ([#1776](https://github.com/sveltejs/kit/issues/1776), [#3555](https://github.com/sveltejs/kit/issues/3555)) | [render.js](https://github.com/sveltejs/kit/blob/main/packages/kit/src/runtime/server/page/render.js) |
| React Router framework mode (incl. SPA mode) | **Yes** | [components.tsx](https://github.com/remix-run/react-router/blob/main/packages/react-router/lib/dom/ssr/components.tsx), [SPA](https://reactrouter.com/how-to/spa) |

SvelteKit `kit.csp`: prerendered pages get **hashes** in a `<meta http-equiv>` tag (no nonces); a meta CSP ignores `frame-ancestors`, `report-uri` and `sandbox` ([config](https://svelte.dev/docs/kit/configuration), [csp.js](https://github.com/sveltejs/kit/blob/main/packages/kit/src/runtime/server/page/csp.js)). If Go also sends a header, both apply ([CSP3](https://www.w3.org/TR/CSP3/#multiple-policies)), so Go's `script-src` needs the boot-script hash, which changes each build.

**Takeaway:** for Svelte, plain Svelte + Vite. For React, React Router in data or declarative mode, or TanStack Router, on plain Vite.

### 4.2 Inline styles

Without `'unsafe-inline'`, `style="…"` attributes and runtime `<style>` elements are blocked; CSSOM property writes are allowed ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/style-src)). `style.cssText` is unclear: CSP3 gates it on `'unsafe-eval'`, MDN contradicts itself, and a bits-ui contributor reported it working ([bits-ui#1995](https://github.com/huntabyte/bits-ui/issues/1995)) *(unverified)*.

| Item | Behaviour | Under `style-src 'self'` |
|---|---|---|
| Svelte 5 dynamic `style={}` / `style:` | CSSOM ([style.js](https://github.com/sveltejs/svelte/blob/main/packages/svelte/src/internal/client/dom/elements/style.js)) | OK (see `cssText`) |
| Svelte 5 static `style="…"` in a template | Parsed via `<template>.innerHTML` | Blocked; lint it out |
| Svelte 5 transitions | Web Animations API ([transitions.js](https://github.com/sveltejs/svelte/blob/main/packages/svelte/src/internal/client/dom/elements/transitions.js)); confirmed under CSP ([svelte#18547](https://github.com/sveltejs/svelte/issues/18547)) | OK |
| Svelte component CSS | `css: 'external'` default emits `.css` files | OK |
| SvelteKit extras | `app.html` style attribute ([#11747](https://github.com/sveltejs/kit/issues/11747)), route announcer static style | Needs workarounds |
| React `style` prop | CSSOM | OK |
| bits-ui 2.24.1 | Positioning via Svelte styles; scroll lock on CSSOM since **2.19.3** ([PR #2175](https://github.com/huntabyte/bits-ui/pull/2175)); PinInput creates an empty `<style>` *(unverified)* | Mostly OK |
| Radix Dialog / AlertDialog / Sheet | Scroll lock injects a runtime-changing `<style>` ([react-style-singleton](https://github.com/theKashey/react-style-singleton)) | **Blocked** |
| Base UI 1.9.0 | `CSPProvider` with `disableStyleElements`; CSSOM scroll lock ([docs](https://base-ui.com/react/utils/csp-provider)) | OK |
| sonner 2.0.8 | Static `<style>` on load; nonce PR closed ([#673](https://github.com/emilkowalski/sonner/pull/673)) | Blocked unless hashed |
| vaul 1.1.2 | Same; unmaintained | Blocked unless hashed |
| svelte-sonner 1.2.3 | CSS compiled into the stylesheet | OK |
| shadcn `ChartStyle` (both) | Injects per-chart `<style>` ([chart.tsx](https://github.com/shadcn-ui/ui/blob/main/apps/v4/registry/new-york-v4/ui/chart.tsx), [chart-style.svelte](https://github.com/huntabyte/shadcn-svelte/blob/HEAD/docs/src/lib/registry/ui/chart/chart-style.svelte)) | **Blocked**; replace with CSS variables |

**Takeaway:** "no inline styles" is reachable on both. Svelte needs fewer patches (lint static `style=`, replace `ChartStyle`, check PinInput). React needs Base UI with `CSPProvider`, plus a different toast and drawer or hash allowances. Fallback for either: `style-src-attr 'unsafe-inline'` with a strict `style-src-elem`.

## 5. PWA tooling (C3)

**vite-plugin-pwa 2.0.0** works with plain Vite for either framework ([docs](https://vite-pwa-org.netlify.app/guide/register-service-worker)):

| `injectRegister` | Emits | Strict CSP |
|---|---|---|
| `'inline'` | An inline script | Not safe |
| `'script'` / `'script-defer'` | External `registerSW.js` | Safe |
| `false` / `'auto'` with `virtual:pwa-register` | Registration bundled into the app | Safe |

`registerType` is `prompt` or `autoUpdate`; `strategies` is `generateSW` or `injectManifest`. The manifest is a `<link rel="manifest">`.

**SvelteKit 3** bundles `src/service-worker` and registers it from the inline boot script unless `serviceWorker.register: false` ([docs](https://svelte.dev/docs/kit/service-workers), [migration](https://svelte.dev/docs/kit/migrating-to-sveltekit-3)). `@vite-pwa/sveltekit` 2.x was just rewritten ([repo](https://github.com/vite-pwa/sveltekit)).

**Takeaway:** plain Vite + vite-plugin-pwa is the most mature path and is the same for both frameworks.

## 6. Multi-app workspace (C2)

Layout for either: `apps/portal`, `apps/admin`, `packages/ui`, `packages/api` (a fetch wrapper that adds CSRF).

- **Two separate Vite builds** give a structural guarantee: Portal's `dist/` contains only what Portal imports. Enforce with `no-restricted-imports` or dependency-cruiser, and by not listing admin packages in Portal's `package.json`. A single multi-page Vite project would put Admin chunks in the same `dist/`.
- **Tailwind v4** ignores `node_modules`: each app needs `@source "../../packages/ui/src"` ([docs](https://tailwindcss.com/docs/detecting-classes-in-source-files)).
- **React:** `shadcn init --monorepo` scaffolds this officially ([docs](https://ui.shadcn.com/docs/monorepo)).
- **Svelte:** a shared library exports with the `svelte` condition ([packaging](https://svelte.dev/docs/kit/packaging)); pointing exports at source within a workspace is common but undocumented *(unverified)*; shadcn-svelte `components.json` aliases must be wired by hand *(unverified)*.

## 7. Go serving, sessions and CSRF (framework-neutral)

- **Serving:** `//go:embed` plus `http.FileServerFS` ([embed](https://pkg.go.dev/embed), [FileServerFS](https://pkg.go.dev/net/http#FileServerFS)). SPA fallback for unknown non-asset paths with `no-cache`; hashed assets immutable.
- **CSP as a header from Go** (only a header carries `frame-ancestors`, reporting and report-only, [CSP3](https://www.w3.org/TR/CSP3/#meta-element)). For a plain Vite build, something like `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'` *(not tested)*. `build.assetsInlineLimit: 0` removes the need for `data:`.
- **CSRF:** `http.CrossOriginProtection` in the standard library since Go 1.25 ([docs](https://pkg.go.dev/net/http#CrossOriginProtection)): rejects unsafe cross-origin browser requests by `Sec-Fetch-Site` or `Origin`, no token. Pair with `SameSite` HttpOnly cookies; optionally a double-submit header from the fetch wrapper. SvelteKit's CSRF settings only apply in Kit's server.

## 8. AI chat (C7)

AI SDK v7 is current (`ai` 7.1.4); v5 and v6 still get patches. Weekly downloads: about 14.6M `@ai-sdk/react`, about 345k `@ai-sdk/svelte`.

**Parity is high** because chat logic lives in a framework-agnostic `AbstractChat` in `ai` ([chat.ts](https://github.com/vercel/ai/blob/main/packages/ai/src/ui/chat.ts)); Svelte's `Chat` is about 50 lines of runes on top ([chat.svelte.ts](https://github.com/vercel/ai/blob/main/packages/svelte/src/chat.svelte.ts)).

| Capability | `@ai-sdk/react` 4.x | `@ai-sdk/svelte` 5.x |
|---|---|---|
| Chat / completion / object | `useChat`, `useCompletion`, `useObject` | `Chat`, `Completion`, `StructuredObject` |
| Transports | ✓ | ✓ |
| Tool calls, tool output, approvals | ✓ | ✓ |
| Data parts, metadata, attachments, regenerate, stop | ✓ | ✓ |
| `resumeStream()` | ✓ | ✓ |
| Automatic `resume: true` | ✓ | ✗ ([#9504](https://github.com/vercel/ai/issues/9504)) |
| `throttle` | ✓ | ✗ |
| MCP Apps, `useRealtime` (experimental) | ✓ | ✗ ([overview](https://ai-sdk.dev/docs/ai-sdk-ui/overview)) |

**AI Elements:** Vercel's React `ai-elements` was deprecated in late Nov 2026 in favour of AI Elements in shadcn/ui ([repo](https://github.com/vercel/ai-elements)). shadcn-svelte shipped the same 21 patterns on 2026-10-14, as a community port.

**Stream protocol** ([docs](https://ai-sdk.dev/docs/ai-sdk-ui/stream-protocol)):

- SSE, one `data: <json>` per chunk, ending `data: [DONE]`; header `x-vercel-ai-ui-message-stream: v1`, unchanged v5 to v7 ([headers](https://github.com/vercel/ai/blob/main/packages/ai/src/ui-message-stream/ui-message-stream-headers.ts)).
- Chunk types: start/finish/abort/error/message-metadata, step start/finish, text-*, reasoning-*, tool-input-*/tool-output-*/tool-approval-*, sources, files, `data-*`, `custom`, `reset-step`, `steering-message` ([ui-message-chunks.ts](https://github.com/vercel/ai/blob/main/packages/ai/src/ui-message-stream/ui-message-chunks.ts)).
- **Stability:** new chunk types arrived in v6, v7.0 and v7.1 without a version bump, and the client **throws on unknown chunk types** ([default-chat-transport.ts](https://github.com/vercel/ai/blob/main/packages/ai/src/ui/default-chat-transport.ts)). Pin `ai` and have Go emit only chunks that version knows.
- Framework-agnostic: a Go server that works with React works with Svelte.
- **Go:** plain SSE; flush per event, send `x-accel-buffering: no`. Existing Go libraries are small or outdated ([coder/aisdk-go](https://github.com/coder/aisdk-go) speaks v4; [aarock1234/ai](https://github.com/aarock1234/ai), [signalridge/aisdk-go](https://github.com/signalridge/aisdk-go) are tiny). An in-house encoder with golden-file tests from real `toUIMessageStream` output is safer *(judgement)*.
- **Cookies and CSRF:** `DefaultChatTransport` uses `credentials: 'same-origin'`, and `headers` can be a per-request function ([http-chat-transport.ts](https://github.com/vercel/ai/blob/main/packages/ai/src/ui/http-chat-transport.ts)).

## 9. Comparison

| Criterion | Plain Svelte 5 + Vite | SvelteKit + adapter-static | React 19 + Vite + shadcn/ui |
|---|---|---|---|
| C1 Static, served by Go | ✅ | ✅ | ✅ |
| C2 Two apps, shared UI | ✅ Manual shadcn-svelte wiring | ✅ Heavier config per app | ✅ Officially scaffolded |
| C3 PWA | ✅ vite-plugin-pwa | ⚠️ Inline-script registration; plugin just rewritten | ✅ vite-plugin-pwa |
| C4 No inline scripts | ✅ | ❌ Per-build hash in Go's header | ✅ Data/declarative router; ❌ framework mode |
| C4 No inline styles | ✅ Mostly | ⚠️ Svelte items plus Kit extras | ⚠️ Base UI + `CSPProvider`; replace sonner, vaul, ChartStyle |
| C5 Cookies and CSRF | ✅ In Go | ✅ In Go | ✅ In Go |
| C6 Polish, Tracearr parity | ✅ Same look; 62/64; stale drawer | ✅ Same | ✅✅ Tracearr's own stack |
| Routing | ⚠️ No official router *(not researched)* | ✅ File-based | ✅ React Router data mode or TanStack |
| C7 AI chat | ✅ Core parity; no auto-resume or throttle | ✅ Same | ✅✅ Features first; ~42× users |
| Ecosystem, bus factor | ⚠️ Small; single maintainers | ⚠️ Same; Kit has a strong core team | ✅ Huge (shadcn still one author) |
| Maintainer preference | ✅ | ✅ | — |

## 10. Recommendation

**Plain Svelte 5 + Vite**, unless Tracearr parity or ecosystem size outweighs the maintainer's preference:

1. The only Svelte option meeting "no inline scripts" without extra build steps.
2. Svelte 5's runtime and bits-ui are already CSP-friendly for styles: less patching than React + Radix + sonner.
3. SvelteKit's strengths (SSR, form actions, remote functions, CSRF) all need a Kit server Foyer won't run; with adapter-static it leaves routing and a CSP-breaking boot script.
4. AI chat is not a blocker: the Go protocol work is identical, `@ai-sdk/svelte` shares the core, and shadcn-svelte has the same AI Elements.

Risks to accept or mitigate:

- **Router:** plain Svelte has no first-party router; pick and vet one (not researched), or use Kit's router with `ssr = false` and accept the hashed boot script.
- **Single maintainers:** vendoring is natural with shadcn-style components; Ark UI Svelte is a fallback.
- **Drawer:** use Sheet on mobile, or vendor and own a drawer.
- **AI SDK lag:** pin `ai`; limit the Go encoder to known chunk types.

**React + Vite** if Tracearr parity, contributor pool, or first access to AI SDK features matters more: shadcn/ui on **Base UI** with `<CSPProvider disableStyleElements>`, React Router data mode or TanStack Router (never framework mode), a non-injecting toast and drawer or hash allowances, vite-plugin-pwa with `injectRegister: false`.

**Avoid SvelteKit + adapter-static** under this CSP, unless a per-build hash in Go's header is acceptable.

### Before committing: a one-day spike

A throwaway Portal shell in the chosen stack, served by Go with `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'`, a `securitypolicyviolation` listener, then open a Dialog, Sheet, Popover, Select, toast, PinInput and a chart in Chrome, Firefox and Safari. This settles the *(unverified)* items, especially `style.cssText` and PinInput.
