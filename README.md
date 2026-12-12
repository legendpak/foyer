# Foyer

Foyer is a private member portal for the people who share a set of self-hosted services. See [GLOSSARY.md](GLOSSARY.md) for the terms used here.

## Layout

```text
frontend/   bun workspace: the Portal and Admin SvelteKit SPAs, and the Playwright tests in e2e/
backend/    Go module: cmd/portal and cmd/admin, each serving its embedded SPA.
            Admin-only packages go in internal/admin, which the Portal may not import
scripts/    the build, and the image and import checks, run by mise tasks and CI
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

`bin/portal` listens on `FOYER_LISTEN` (default `:8080`) and `bin/admin` on `FOYER_UI_LISTEN` (default `:8081`). Each binary's `healthcheck` subcommand checks the server running at the same address.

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
