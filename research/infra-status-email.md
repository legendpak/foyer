# Status and email sources in the infra repo

Research for issue #7. The question: what does the infra repo already run that Foyer could use for per-service status
on the **Member** dashboard, for sending the **Invite** email, and for admin notifications?

Findings come from reading the infra repo's configuration, which is private. They are recorded here by role and by
open-source product or protocol name only. Product behaviour is cited to its upstream docs.

## Summary

| Need | What exists | Usable by Foyer as is? |
|---|---|---|
| Per-service up/down | An external uptime checker (Gatus) probing the public apps; a metrics store (VictoriaMetrics) with per-container state; Alertmanager | Not directly. None of the read APIs is reachable by a service today. Each needs an infra-repo change. |
| Invite email | An SMTP relay at a third-party transactional email provider, used by one app | Yes in principle, with a new per-app credential and sender address from the infra repo. |
| Admin notifications | A chat-service webhook shared by all infrastructure monitoring alerts, and a separate one for deploy notices | The infra repo's rule forbids per-service webhooks, so Foyer would reuse the monitoring webhook or ask for an exception. |

## 1. Service status

### 1a. Uptime checker (Gatus)

- Runs on a host separate from the services it watches, so it stays up when they go down.
- Probes the public apps over HTTPS each minute: the media server, the identity provider, and a few other public apps,
  plus the telemetry hub and IPv6/DNS reachability. Endpoints are grouped (for example "Public applications",
  "Internal services"). Several endpoints declare a nightly maintenance window.
- Keeps results in SQLite and alerts to the chat webhook on failure and recovery.
- Its web UI and API are published only through a tunnel behind an access policy that admits the maintainer alone.
  A server-side client such as Foyer cannot reach it without a new access rule (for example a service token) or a
  private network path.
- It probes only the public apps. Services a **Member** may see that are not in its list would show no status.

Gatus exposes a JSON API: `GET /api/v1/endpoints/statuses` lists every endpoint with recent results, and
`GET /api/v1/endpoints/{key}/statuses` returns one, where the key is built from the group and name. It also serves
per-endpoint health and uptime badges. Source: [Gatus README, API section](https://github.com/TwiN/gatus#api).

This is the closest match to "is service X up for a **Member**", because it checks the public URL the **Member**
uses.

### 1b. Metrics store (VictoriaMetrics, Prometheus query API)

- A single-node VictoriaMetrics hub receives metrics from every host. Series carry `host` and `zone` labels.
- Each host that runs rootless containers publishes, every minute, `quadlet_unit_ok` (unit is in its declared state)
  and `quadlet_container_healthy` (container passes its health check), labelled by host, account and unit. Alert rules
  fire on these after 10 minutes.
- The query API (`/api/v1/query`) is reachable only on the hub host's loopback, by Grafana, the hub's own dashboard
  and a read-only agent tool. The hub's network listener accepts only metric and log writes plus a health check.
- Container names are infrastructure names, not **Member**-facing service names. Foyer would need a mapping in
  configuration.

The query API is the Prometheus HTTP API, which VictoriaMetrics implements. Sources:
[Prometheus HTTP API](https://prometheus.io/docs/prometheus/latest/querying/api/),
[VictoriaMetrics Prometheus querying API](https://docs.victoriametrics.com/victoriametrics/url-examples/#apiv1query).

### 1c. Alertmanager

Alertmanager holds the firing alerts, including the container down and unhealthy alerts above. Its API v2
(`GET /api/v2/alerts`, filterable by label) sits behind a forward-auth login, so a service cannot call it either.
Source: [Alertmanager API v2 spec](https://github.com/prometheus/alertmanager/blob/main/api/v2/openapi.yaml).

### Options for Foyer

1. **Read the uptime checker's API** (recommended). It probes from outside, as a **Member** would, groups endpoints,
   and knows maintenance windows. Needs: an infra-repo change giving Foyer's **Admin** (not the **Portal**) a
   credential or private path to the API, and probes for any further services Foyer lists. Foyer maps its services
   to endpoint keys in configuration.
2. **Query the metrics store.** Gives per-container health for every service on a host with rootless containers,
   including private ones. Needs: a read-only, authenticated query route to the hub, which does not exist; and a
   mapping from containers to services. It reports container health, not whether the public URL works.
3. **Probe from Foyer itself.** No infra change, but duplicates the uptime checker and sees only what Foyer's host can
   reach.

## 2. Sending email

- One app sends email through an SMTP relay of a third-party transactional email provider: submission port with
  STARTTLS, a relay username in the app's configuration, and a sender address on the deployment's base domain.
- The SMTP password is kept in the infra repo's secrets manager and mounted into the app's container as a file.
  The app reads it from the file at start.
- The sending domain's DNS records for the provider are maintained outside the infra repo's DNS-as-code.
- The identity provider has no SMTP configured, so it sends no email today.

For Foyer: the **Admin** can send the **Invite** email over SMTP submission (STARTTLS) to such a relay. The infra repo
would provide the host, port, username, sender address and a password file, following its existing pattern.
Foyer should read the password from a file path in configuration, not from an environment variable or argument.
Standard: [RFC 6409, message submission](https://www.rfc-editor.org/rfc/rfc6409);
[RFC 3207, SMTP STARTTLS](https://www.rfc-editor.org/rfc/rfc3207).

Open question for the maintainer: reuse the existing relay account with a new sender address, or create a separate
credential for Foyer.

## 3. Admin notifications

- All infrastructure monitoring alerts (uptime checker and Alertmanager) post to one chat-service webhook. Deploy
  notices post to a second one.
- The infra repo's secrets guide says not to add per-service webhooks.
- Webhook URLs are secrets, delivered to each consumer as a file.

For Foyer: audit messages could go to the shared monitoring webhook, or Foyer could raise an alert that Alertmanager
routes there. Either way the webhook URL comes from a secret file named in configuration. Whether audit messages
belong in the monitoring channel, or need the infra repo's rule to change, is a decision for the maintainer.

## Infra-repo changes these options would need

- A credential or private path for Foyer's **Admin** to read the uptime checker's API, and probes for any further
  services Foyer shows.
- An SMTP credential and sender address for Foyer, delivered as a secret file.
- The monitoring webhook delivered to Foyer as a secret file, or a decision to send audit events another way.
