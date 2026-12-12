# Deploying Foyer

This is what Foyer needs from whoever deploys it: listeners, configuration, secret files, the Service catalog and the identity provider's side. [GLOSSARY.md](../GLOSSARY.md) explains the terms. [examples/](../examples) holds a complete example for both apps.

This is the contract for version 1, and parts of it aren't built yet. **Don't deploy Admin yet:** its UI has no sign-in and doesn't check the trusted networks.

Both apps check their configuration at startup and refuse to start if anything is wrong. The error names the variable or catalog entry of each problem, and never shows a variable's value. The checks are local: the apps start while the identity provider, media server and other systems are down.

## Listeners

| App | Variable | Default | Who may reach it |
|---|---|---|---|
| Portal | `FOYER_LISTEN` | `:8080` | Members, through the reverse proxy |
| Admin UI | `FOYER_UI_LISTEN` | `:8081` | trusted networks only, through the reverse proxy |
| Admin internal API | `FOYER_INTERNAL_LISTEN` | `unix:/run/foyer/admin.sock` | the Portal only |

- Give Admin its own host name. It can't share the Portal's origin.
- Mount the socket's directory into the Admin and Portal containers and nowhere else. Admin creates the socket with mode `0660`, so run both containers with the same UID or a shared group. The directory must not be accessible to everyone: use `0770` or tighter. If you use `tcp:host:port` instead, make sure only the Portal can reach it.
- `/healthz` on the Portal and Admin UI listeners answers `ok`. Each image's `healthcheck` subcommand calls it, and needs only the listen variable.
- The images run as any non-root user on a read-only root filesystem. Admin writes to `FOYER_DATA_DIR` and the socket's directory.

## Variables

- An unknown `FOYER_*` variable stops the app. The two apps know different variables, so don't share one environment file between them.
- A variable set to nothing counts as unset.
- Lists are separated by commas. Durations look like `7d`, `12h` or `30m`.
- Secrets are only ever given as the path of a file, in the variables that end in `_FILE`.
- **Origin** means `https://` and a host, without a path. **Base URL** means `https://` or `http://`, a host and optionally a path. Use `http://` only on a private network, because API keys travel over it. No URL may hold credentials, a query or a fragment.

### Portal

| Variable | Required | Value |
|---|---|---|
| `FOYER_ORIGIN` | yes | the Portal's origin |
| `FOYER_LISTEN` | no | TCP address; default `:8080` |
| `FOYER_CATALOG_FILE` | yes | path of the [Service catalog](#service-catalog) |
| `FOYER_OIDC_ISSUER` | yes | the identity provider's issuer, exactly as it writes it in ID tokens. Must be `https://`, except on a loopback address |
| `FOYER_OIDC_CLIENT_ID` | yes | the Portal's OIDC client |
| `FOYER_OIDC_CLIENT_SECRET_FILE` | yes | [single secret](#secret-files) |
| `FOYER_SESSION_KEYS_FILE` | yes | [key list](#secret-files) that seals session cookies |
| `FOYER_ADMIN_URL` | yes | Admin's internal API: `unix:/run/foyer/admin.sock` or `http://host:port` |
| `FOYER_ADMIN_TOKEN_FILE` | yes | [token file](#secret-files) with exactly one token |

### Admin

| Variable | Required | Value |
|---|---|---|
| `FOYER_ORIGIN` | yes | Admin's origin |
| `FOYER_PORTAL_ORIGIN` | yes | the Portal's origin, used in Invite links. Must differ from Admin's |
| `FOYER_UI_LISTEN` | no | TCP address; default `:8081` |
| `FOYER_INTERNAL_LISTEN` | no | `unix:/path` or `tcp:host:port`; default `unix:/run/foyer/admin.sock`. Must not share an address with `FOYER_UI_LISTEN` |
| `FOYER_TRUSTED_NETWORKS` | yes | networks that may use the Admin UI, such as `192.0.2.0/24`, or single IP addresses |
| `FOYER_PROXY_ADDRESSES` | no | networks or IP addresses of the reverse proxy, whose `X-Forwarded-For` Admin believes; default none |
| `FOYER_CATALOG_FILE` | yes | the same [Service catalog](#service-catalog) the Portal reads |
| `FOYER_DATA_DIR` | yes | directory for the database and its nightly snapshots. Back it up |
| `FOYER_OIDC_ISSUER` | yes | as for the Portal |
| `FOYER_OIDC_CLIENT_ID` | yes | Admin's own OIDC client |
| `FOYER_OIDC_CLIENT_SECRET_FILE` | yes | [single secret](#secret-files) |
| `FOYER_PORTAL_CLIENT_ID` | yes | the Portal's OIDC client. Admin accepts Members' ID tokens only if they were issued to it |
| `FOYER_ADMIN_GROUP` | yes | name of the identity-provider group whose members may use Admin |
| `FOYER_ENCRYPTION_KEYS_FILE` | yes | [key list](#secret-files) that encrypts credentials in the database |
| `FOYER_PORTAL_TOKENS_FILE` | yes | [token file](#secret-files): every token Admin accepts from the Portal |
| `FOYER_IDP_API_URL` | no | base URL of the identity provider's admin API; default the issuer's origin |
| `FOYER_IDP_API_KEY_FILE` | yes | [single secret](#secret-files) |
| `FOYER_MEDIA_URL` | yes | base URL where Admin reaches the media server |
| `FOYER_MEDIA_API_KEY_FILE` | yes | [single secret](#secret-files) |
| `FOYER_MEDIA_PUBLIC_URL` | if `FOYER_MEDIA_URL` is `http://` | `https://` base URL where Members' browsers open the media server; default `FOYER_MEDIA_URL` |
| `FOYER_REQUESTS_URL` | no | base URL where Admin reaches the requests app. Without it, Members can't discover or request titles |
| `FOYER_REQUESTS_API_KEY_FILE` | with `FOYER_REQUESTS_URL` | [single secret](#secret-files) |
| `FOYER_STATUS_URL` | no | base URL of the uptime checker. Without it, every Service status is unknown |
| `FOYER_STATUS_HEADERS_FILE` | no | [header file](#secret-files), sent with every request to the uptime checker. Needs `FOYER_STATUS_URL` |
| `FOYER_SMTP_URL` | no | `smtps://host[:port]` (TLS, default port 465) or `smtp://host[:port]` (STARTTLS, default port 587). Mail is never sent without TLS. Without SMTP, Admin only shows the Invite link |
| `FOYER_SMTP_USERNAME` | with `FOYER_SMTP_URL` | |
| `FOYER_SMTP_PASSWORD_FILE` | with `FOYER_SMTP_URL` | [single secret](#secret-files) |
| `FOYER_SMTP_FROM` | with `FOYER_SMTP_URL` | sender, such as `foyer@example.test` or `Foyer <foyer@example.test>` |
| `FOYER_BREACHED_PASSWORDS_URL` | no | base URL of the breached-password range API; default the public one |
| `FOYER_INVITE_LIFETIME` | no | how long an Invite stays valid; default `7d` |
| `FOYER_SESSION_IDLE` | no | Admin sign-out after this long without use; default `1h` |
| `FOYER_SESSION_MAX` | no | Admin sign-out after this long in any case; default `12h` |

### Secret files

A secret file must exist and not be empty. Foyer doesn't check its mode.

| Kind | Content | Make one with |
|---|---|---|
| Single secret | one line | issued by the other system |
| Key list | one base64 key of 32 bytes per line, current key first. Keep the previous key on the second line while rotating | `openssl rand -base64 32` |
| Token file | one token per line, each made from at least 32 random bytes | `openssl rand -hex 32` |
| Header file | one `Name: value` per line | issued by the other system |

To replace the Portal's token without downtime, add the new one to `FOYER_PORTAL_TOKENS_FILE` and restart Admin, put it in the Portal's `FOYER_ADMIN_TOKEN_FILE` and restart the Portal, then remove the old one.

## Service catalog

One YAML file, with its icons next to it, mounted into both apps at any path. The apps read it at startup, so a change needs a restart. [examples/catalog.yaml](../examples/catalog.yaml) is a complete one.

| Field | Required | Value |
|---|---|---|
| `serviceGroups` | yes | map of the identity-provider groups that give access to services, at least one. Each value is `{}` |
| `trustTiers` | no | list of `tier` (a name) and `group` (the identity-provider group that grants it), lowest first |
| `services` | yes | list of services, at least one, in the order Members see them |
| `services[].id` | yes | lowercase letters, digits and single hyphens. Keep it stable |
| `services[].name` | yes | |
| `services[].description` | no | |
| `services[].icon` | yes | `.svg` or `.png` file, relative to the catalog and inside its directory |
| `services[].url` | yes | absolute `https://` URL |
| `services[].groups` | yes | at least one of `serviceGroups`. A Member in any of them sees the service |
| `services[].links` | no | list of `label` and `url`: an absolute `https://` URL or a `/docs/…` path |
| `services[].status.check` | no | the service's endpoint key in the uptime checker |

Group names are the `name` the identity provider puts in the `groups` claim. Foyer ignores groups the catalog doesn't name.

The apps also refuse a catalog with an unknown field, a repeated service id, tier or tier group, a service naming an undeclared group, a group that is both a Service group and a tier's, or a missing or invalid icon.

The catalog isn't a security boundary. It hides links, and each service must still restrict who signs in.

## Identity provider

Both apps use the authorization code flow with PKCE, a client secret, and the scopes `openid profile email groups offline_access`.

| | Portal client | Admin client |
|---|---|---|
| Callback URL | `https://<portal>/auth/callback` | `https://<admin>/auth/callback` |
| Logout callback URL | `https://<portal>/` | `https://<admin>/` |
| Launch URL | `https://<portal>/` | none |
| Restricted to groups | every group in `serviceGroups` | the admin group |
| Refresh-token lifetime | 30 days | the default; Admin ends sessions after `FOYER_SESSION_MAX` |

When you add a Service group to the catalog, also add it to the Portal client.

## Outbound access

- **Portal:** the identity provider.
- **Admin:** the identity provider, the media server, the requests app, the uptime checker, the SMTP relay and the breached-password API.
