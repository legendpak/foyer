# Foyer

Foyer is a private member portal for the people who share a set of self-hosted services. See [GLOSSARY.md](GLOSSARY.md) for the terms used here.

## Layout

```text
frontend/   bun workspace: the Portal and Admin SvelteKit SPAs, and the Playwright tests in e2e/
backend/    Go module: cmd/portal and cmd/admin, each serving its embedded SPA
docs/       deployment.md: what Foyer needs from whoever deploys it
examples/   an example configuration and Service catalog
scripts/    build and image checks for mise tasks and CI, and running an app locally
```

## Development

Install [mise](https://mise.jdx.dev), then:

```sh
mise trust && mise install
mise run build            # both SPAs, then both apps into bin/
mise run check:go
mise run check:frontend
mise run check:e2e        # first: cd frontend && bunx playwright install --with-deps --only-shell chromium
```

Both apps refuse to start without a complete, valid configuration. [docs/deployment.md](docs/deployment.md) describes it. `mise run build` writes an example one to `bin/example`, with newly generated secrets, and this runs an app with it:

```sh
scripts/run-example portal                        # on :8080
scripts/run-example admin FOYER_UI_LISTEN=:9081   # overriding a variable
```

Each binary's `healthcheck` subcommand checks the server running at the address the app is configured to listen on.

Build and check an image:

```sh
podman build -f Containerfile.portal -t foyer-portal .
CONTAINER_ENGINE=podman scripts/check-image portal foyer-portal
```

## Images

CI publishes `ghcr.io/legendpak/foyer-portal` and `ghcr.io/legendpak/foyer-admin` for amd64 and arm64. Every merge to `main` gets the tag `sha-<short>`, and the tag `main` follows the newest commit. A signed `vX.Y.Z` git tag gets `X.Y.Z` and `latest`, with attestations that `gh attestation verify` checks:

```sh
gh attestation verify oci://ghcr.io/legendpak/foyer-portal:X.Y.Z --repo legendpak/foyer
```
