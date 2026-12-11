# Media server admin API for Onboarding

Research for issue #4. During **Onboarding**, a new **Member** sets their own Jellyfin password through Foyer's private **Admin** app; **Existing members** keep theirs. Every claim comes from upstream source at the versions the infra repo pins, cited by URL and line. The infra repo is described, not quoted.

## Versions

| Component | Version | Pinning in the infra repo |
|---|---|---|
| Jellyfin server | **12.4** | Built from a pinned nixpkgs revision (`jellyfin` package, tag `v12.4`) |
| Seerr | **v3.5.2** | Container image `ghcr.io/seerr-team/seerr:v3.5.2`, digest-pinned |
| OpenTofu Jellyfin provider | `thephaseless/jellyfin` **0.9.0** | Targets Jellyfin 12.4 |
| OpenTofu Seerr provider | `josh-archer/seerr` **2.4.12** | Only imports Jellyfin users and sets Seerr emails |

**How the infra repo provisions users today:** OpenTofu creates each Jellyfin user with a random 24-character first password and `lifecycle { ignore_changes = [password] }`, exposes the first passwords as a sensitive output that is handed over once, and imports every Jellyfin user into Seerr through Seerr's "import from Jellyfin" API. After the first sign-in, users change their password in Jellyfin and the apply never resets it.

Source prefixes:

- `JF` = `https://github.com/jellyfin/jellyfin/blob/v12.4/`
- `SR` = `https://github.com/seerr-team/seerr/blob/v3.5.2/`
- `TP` = `https://github.com/thephaseless/terraform-provider-jellyfin/blob/v0.9.0/`

## 1. Set a user's password without the current one

**Endpoint:** `POST /Users/Password?userId={userId}` with body `UpdateUserPassword` (`JF Jellyfin.Api/Controllers/UserController.cs` L270–317). Body fields: `CurrentPw`, `CurrentPassword` (old SHA-1 field), `NewPw`, `ResetPassword` (`JF Jellyfin.Api/Models/UserDtos/UpdateUserPassword.cs`). The old route `POST /Users/{userId}/Password` still works but is `[Obsolete]` and hidden from OpenAPI (L330–340); use the query-string form.

**Behaviour (L279–316):**

1. The target is `userId ?? <caller's user id>`; 404 if the user does not exist.
2. `RequestHelpers.AssertCanUpdateUser(User, user, restrictUserPreferences: true)`; 403 if it fails.
3. If `ResetPassword` is true, it calls `UserManager.ResetPassword`, which is `ChangePassword(userId, string.Empty)` (`JF Jellyfin.Server.Implementations/Users/UserManager.cs` L419–422).
4. Otherwise it checks the current password **only** when the caller is not an Administrator, or passed their own id. An admin changing **another** user's password needs no `CurrentPw`.
5. `ChangePassword(user.Id, NewPw ?? "")`, then `RevokeUserTokens(user.Id, currentToken)`.

**`ResetPassword` removes the password; it does not issue a reset.** An empty new password stores `null` (`JF Jellyfin.Server.Implementations/Users/DefaultAuthenticationProvider.cs` L99–102), and a null password accepts an empty password at login (L62). So `ResetPassword: true`, or a missing or empty `NewPw`, leaves a non-admin account with **no password**. Only administrators are protected against an empty password (`UserManager.cs` L438–441). The server enforces no length or complexity rule.

**Session revocation:** `RevokeUserTokens` logs out every device of the target user except the caller's token (`JF Emby.Server.Implementations/Session/SessionManager.cs` L1862–1878). With an API key, all of the member's Jellyfin sessions end.

**Authentication:** an API key or an admin user token both work. `CustomAuthenticationHandler` gives the `Administrator` role to any API key and to users with `IsAdministrator` (`JF Jellyfin.Api/Auth/CustomAuthenticationHandler.cs` L53–58). With an API key the caller id is `Guid.Empty`, so the "own id" branch never applies. The OpenTofu provider relies on the same behaviour (`TP internal/client/users.go` L101–117). Recommendation: a dedicated API key for Foyer, so it can be audited and revoked on its own. Always pass `userId`: without it an API key resolves to an empty id and gets 404, and an admin user token would target the admin's own account.

## 2. Find a user, and tell "never signed in"

**Find by name:** there is no name filter. `GET /Users` returns every user to an admin or API key (`UserController.cs` L91–100, `Get()` L602–632). Filter by `Name` client-side, case-insensitively, as Jellyfin does (`NormalizedUsername == name.ToUpperInvariant()`, `UserManager.cs` L154–164). Then use `GET /Users/{userId}`. Do not use `GET /Users/Public`: it hides hidden users and those blocked by device or network rules.

**Fields in `UserDto`** (`UserManager.GetUserDto`, `UserManager.cs` L452–462):

| Field | Behaviour | As a "never signed in" signal |
|---|---|---|
| `LastLoginDate` | Set only when `AuthenticateUser(..., isUserSession: true)` succeeds (`UserManager.cs` L655–669): `AuthenticateByName` and Quick Connect (`SessionManager.cs` L1734–1738). The password endpoint's current-password check passes `false` (`UserController.cs` L299–303). Null for a new user. | **Weak.** Any successful `AuthenticateByName` sets it, **including signing in to Seerr**, which authenticates through Jellyfin (`SR server/api/jellyfin.ts` L183–199). Also null for an old account that never signed in. |
| `LastActivityDate` | Set at sign-in, refreshed by session activity at most once a minute (`SessionManager.cs` L261–275). API-key calls do not touch it. | Same limits. |
| `HasPassword` / `HasConfiguredPassword` | `[Obsolete]`; default `true`; no longer populated (`JF MediaBrowser.Model/Dto/UserDto.cs` L54–66). | Useless. |
| `Policy.InvalidLoginAttemptCount` | Failed-sign-in counter, reset on success. | Not a signal. |

**Conclusion:** Jellyfin cannot reliably tell whether a user has set their own password. The hash is never returned, and the sign-in dates move with any sign-in, including Seerr with the first password. Foyer should decide "new member" from **its own state** (set on the **Invite**), with `LastLoginDate == null` only as an extra fail-closed guard. Expect false refusals when a new member signs in somewhere with the first password before onboarding; the maintainer needs an override. Never "verify" a first password by calling `AuthenticateByName`: it sets `LastLoginDate`, creates a session, and counts toward lockout on failure.

## 3. Can a user be stopped from changing their own password?

Yes, but only with much more. For a non-admin acting on themselves, `AssertCanUpdateUser(..., restrictUserPreferences: true)` returns `user.EnableUserPreferenceAccess` (`JF Jellyfin.Api/Helpers/RequestHelpers.cs` L94–112). The flag defaults to `true` (`JF MediaBrowser.Model/Users/UserPolicy.cs` L46, L120); setting it `false` makes self-service password changes return 403. The same check also gates `UpdateUser` (`UserController.cs` L367), `UpdateUserConfiguration` (L482), per-item user data (`ItemsController.cs` L1087, L1144) and avatar upload and delete (`ImageController.cs` L113, L219). Too broad for this purpose. The PIN-based `ForgotPassword` flow is separate and only works from the local network (`UserController.cs` L541–556).

## 4. Seerr when the Jellyfin password changes

- **Seerr does not store the Jellyfin password for imported users.** Each Jellyfin-mode sign-in calls Jellyfin `AuthenticateByName` with the typed password (`SR server/routes/auth.ts` L318–336); an existing user, matched by Jellyfin id, only gets name and avatar updated (L444–468). The new password works at once; the old one stops working.
- Users imported through `import-from-jellyfin` (`SR server/routes/user/index.ts` L756+), the infra repo's path, have no local Seerr password.
- A user Seerr **creates at first sign-in** (not imported) gets a bcrypt hash of the typed password (`auth.ts` L504–509). With Seerr's local password sign-in enabled, that hash can drift from Jellyfin. Not relevant while every member is pre-imported.
- The per-user Jellyfin token Seerr keeps is used only for owner sign-in, Quick Connect and account linking (`auth.ts` L380, L412, L782; `server/routes/user/usersettings.ts` L451, L594); server calls use Seerr's Jellyfin API key. Token revocation does not break Seerr.
- Existing Seerr sessions continue: the session is Seerr's own cookie (`SR server/middleware/auth.ts`, `checkUser`).

## 5. Does OpenTofu see the change as drift?

No, for two reasons:

1. The provider cannot read the password back. It marks `password` as written elsewhere (`TP internal/provider/user_resource.go` L64), and `Read` fills state only from `GET /Users/{id}` (L356–380).
2. The infra repo sets `ignore_changes = [password]`, so `Update` never reaches its password branch (`user_resource.go` L412–416), which would otherwise overwrite the member's password.

The first-password output keeps showing the original random password after the member replaces it: stale and harmless.

## 6. What would break the flow

1. `ResetPassword: true`, or an empty or missing `NewPw`, removes the password. Foyer must always send a strong, non-empty `NewPw` and never set `ResetPassword`.
2. Omitting `userId` gives 404 with an API key, or targets the admin's own account with a user token.
3. "New member" cannot be derived from Jellyfin. Use Foyer's own state; `LastLoginDate == null` only as a fail-closed guard.
4. The admin call skips the current password entirely. **Admin** must only ever target the signed-in **Member**'s own Jellyfin id, resolved from their identity-provider username (equal to the Jellyfin username), never from user input.
5. All of the member's Jellyfin sessions end after the change. Harmless at onboarding; tell them to sign in again.
6. Seerr local-password drift only if Seerr creates accounts at sign-in with local password sign-in on.
7. Re-creating a Jellyfin user gives a new id and first password and leaves a stale Seerr account. Treat a changed Jellyfin id as a new member.
