# Identity provider API and UI for Onboarding

Research for issue #3. Scope: Pocket-ID **v2.19.3**, the version the infra repo pins (image tag `v2.19.3-distroless`). Every claim comes from the pocket-id/pocket-id source at tag `v2.19.3`; `…/` stands for `https://github.com/pocket-id/pocket-id/blob/v2.19.3/`. The infra repo manages users and groups with the `irashack/pocketid` OpenTofu provider, 3.2.3.

## 1. Create a login code for a user (admin)

- **Endpoint:** `POST /api/users/{id}/one-time-access-token`, scope `users:write` (admins only). Route `…/backend/internal/onetimeaccess/module.go#L71-L75`, handler `…/backend/internal/onetimeaccess/handler.go#L29-L61`.
- **Request:** `{"ttl": <duration>}` (`…/backend/internal/onetimeaccess/dto.go#L7-L9`). A Go duration string (`"10m"`) or seconds (`…/backend/internal/utils/json_util.go#L19-L43`). Missing or 0 means **15 minutes** (`handler.go#L18`, `#L46-L49`). Otherwise more than 1 s and at most **31 days** (`…/backend/internal/dto/validations.go#L42`, `#L51-L57`). `{id}` is the user's internal id, which is also the OIDC `sub`.
- **Response:** `201 {"token": "<code>"}` (`handler.go#L59`). **6 characters** when `ttl ≤ 15m`, **12** when longer, from an unambiguous alphabet (`…/backend/internal/onetimeaccess/service.go#L266-L287`). Stored with a TTL and consumed atomically: single use (`service.go#L157-L194`).
- **Checks:** only that the user exists (`service.go#L140-L155`). **No** check for admin status, existing passkeys or disabled users; a disabled user is refused only at redemption (`service.go#L210-L212`).
- **Redeem URL:** `<APP_URL>/lc/<code>`, optionally `?redirect=<path>` (`service.go#L112-L119`). The frontend forwards `/lc/<code>` to `/login/alternative/code?code=…&redirect=…` (`…/frontend/src/routes/lc/[code]/+page.ts`), which calls `POST /api/one-time-access-token/{code}` automatically (`…/frontend/src/routes/login/alternative/code/+page.svelte#L40-L62`). The exchange sets the session cookie (`handler.go#L131-L171`).
- **Email variant:** `POST /api/users/{id}/one-time-access-email`, gated by `EMAIL_ONE_TIME_ACCESS_AS_ADMIN_ENABLED` (`service.go#L58-L65`). Not needed by Foyer.

## 2. Does a user have a passkey? (admin)

- **Endpoint:** `GET /api/users/{id}/webauthn-credentials`, scope `users:read` (`…/backend/internal/controller/user_controller.go#L37`, `#L83-L110`).
- **Response:** an array of `WebauthnCredentialDto` (`id`, `name`, `credentialID`, `attestationType`, `transport`, `backupEligible`, `backupState`, `aaguid`, …) (`…/backend/internal/dto/webauthn_dto.go#L8-L20`). Non-empty means "has a passkey". An empty list may be JSON `null`; treat `null` and `[]` alike.

## 3. The stock UI after a login-code sign-in

- After the exchange the page navigates to `redirect`, or to `/settings` without one (`…/frontend/src/routes/login/alternative/code/+page.ts`, `+page.svelte#L45-L52`). A non-same-origin redirect shows "invalid redirect URL".
- Only the `/settings` layout prompts for a passkey: with none, and no "skip" timestamp in localStorage, it sends the user to `/signup/add-passkey` (`…/frontend/src/routes/settings/+layout.ts#L32-L37`). A redirect elsewhere never prompts.
- **The user can leave without a passkey:** the add-passkey page has **"Skip for now"**, which suppresses the prompt for 24 hours (`…/frontend/src/routes/signup/add-passkey/+page.svelte#L48-L67`).
- **After enrolment** the page always goes to `/settings/account` (`#L44-L46`). No return URL: the stock UI cannot send the user back to Foyer.
- **Return URL:** only to a Pocket-ID path. `?redirect=/settings/account` gets the passkey prompt but strands the user in Pocket-ID. `?redirect=/authorize?client_id=…` returns to Foyer through OIDC (`/authorize` is a backend route, `…/backend/internal/oidc/module.go#L150-L154`; untested whether `goto` falls back to a full load) but skips the passkey prompt.

## 4. Look up users

- **By `sub`:** `GET /api/users/{id}`, scope `users:read` (`user_controller.go#L33`, `#L145-L166`). The id is the `sub` claim (`…/backend/internal/oidc/claims_service.go#L172`).
- **By username:** no exact match. `GET /api/users?search=<term>` does a substring `LIKE` across email, names and username (`…/backend/internal/service/user_service.go#L70-L87`); filter for an exact `username` client-side. `filters[isAdmin]` and `filters[disabled]` exist; `username` is not filterable (`…/backend/internal/model/user.go#L16-L26`).
- **`UserDto`:** `id`, `username`, `email`, `emailVerified`, `isAdmin`, `disabled`, `userGroups[]` (`…/backend/internal/dto/user_dto.go#L11-L27`), groups preloaded (`user_service.go#L72-L75`, `#L95-L97`). `GET /api/users/{id}/groups` also exists (`user_controller.go#L36`).

## 5. OIDC

- **Groups:** the `groups` scope gives a `groups` claim of group **names** (`claims_service.go#L182-L188`).
- Scopes `openid profile email groups offline_access`; claims include `auth_time` and `amr`; `prompt` accepts `none`, `login`, `consent`, `select_account` (`…/backend/internal/controller/well_known_controller.go#L99-L126`).
- **`prompt=login` and `max_age`** force reauthentication (`…/backend/internal/oidc/authorization_service.go#L325-L333`, `#L819-L834`); so does the per-client `requiresReauthentication`. Reauthentication needs a WebAuthn assertion, or a session issued by a passkey sign-in (`amr` = `phr`) less than a minute ago (`…/backend/internal/webauthn/handler.go#L192-L218`, `…/backend/internal/webauthn/service.go#L466-L494`). A login-code session (`amr` = `otp`) **cannot** pass reauthentication without a passkey.
- **`amr`** carries the session's original sign-in method (`claims_service.go#L133-L134`, `authorization_service.go#L367-L380`). After a login-code sign-in it stays `["otp"]`, even after a passkey reauthentication; only `auth_time` changes.
- **PKCE:** `S256` and `plain`; required for public clients (`…/backend/internal/oidc/provider.go#L53`), optional per client via `pkceEnabled` (`authorization_service.go#L806-L817`).
- **Confidential clients:** supported (`client_secret_basic`, `client_secret_post`). `isGroupRestricted` limits a client to groups (`…/backend/internal/dto/oidc_dto.go`).

## 6. API keys, rate limits, switches

- **API keys cannot be scoped.** A key (`X-API-Key`) gets every scope its owner's role allows; an admin-owned key has every admin scope, including deleting users and passkeys and changing configuration (`…/backend/internal/middleware/authenticator.go#L20`, `#L119-L157`; `…/backend/internal/authz/scope.go#L140-L154`). Keys need an expiry (`…/backend/internal/apikey/dto.go#L7-L11`) and can only be created from a browser session (`scope.go#L80-L83`).
- **Rate limits** (per-IP token bucket, `…/backend/internal/middleware/rate_limit.go#L49-L63`):

  | Policy | Applies to | Rate | Burst |
  |---|---|---|---|
  | General API | all of `/api` | 100/s | 300 |
  | Code exchange | `POST /api/one-time-access-token/{code}` | 1 per 10 s | 5 |
  | Code email | one-time access email requests | 2 per 10 min | 5 |

  Admin code creation is covered only by the general limit. `DISABLE_RATE_LIMITING` turns all limits off.
- **Switches:** the two email flags default to `false` (`…/backend/internal/appconfig/model.go#L52-L53`, `#L158-L159`) and gate only the email endpoints. Admin code creation and code exchange cannot be turned off.

## 7. Risks to the planned flow

1. **The stock UI cannot enforce the passkey.** "Skip for now" exists, and enrolment ends at `/settings/account` with no way back. Foyer must check `GET /api/users/{id}/webauthn-credentials` itself, for example from its own tab with a "Continue" button.
2. **`amr` cannot prove a passkey** (stays `otp`). To prove the member can use one, start OIDC with `prompt=login` or `max_age=0`, or set `requiresReauthentication` on Foyer's client: Pocket-ID then demands a WebAuthn assertion.
3. **Admin must enforce its own refusals.** Pocket-ID issues codes for admins, disabled users and users who already have passkeys. Check `isAdmin`, `disabled` and the passkey list right before creating the code. Redeeming a code for an admin gives a full admin session.
4. **Admin's API key has every admin right.** Keep it only in **Admin**; consider a dedicated admin owner and a short expiry.
5. **Short codes are short.** `ttl ≤ 15m` gives 6 characters, guarded only by the per-IP exchange limit. A TTL just over 15 minutes gives 12 characters.
6. **Email verification can block authorization.** If verification is "required" and `emailVerified` is false, `/authorize` fails (`…/backend/internal/emailverification/pending.go#L9-L16`, `…/backend/internal/authz/scope.go#L137-L138`). Declare verified emails or leave the setting off.
7. **Same browser.** The login code creates the Pocket-ID session in whichever browser opens it; passkey creation and the OIDC return must happen there too.
8. **No conflict with the infra repo:** this flow changes no users or groups; members own their passkeys.
