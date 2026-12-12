# Agent instructions

## Public repository

This repository is public under a pseudonym. Everything in it — code, docs, tests, commits, issues, PRs, comments — must stay free of private details:

- No real domains, hostnames, IP addresses, network or host names, usernames, emails or secret names. Use `example.com` / `example.test` (RFC 2606) and placeholders.
- Name infrastructure by role, not product or location: "the identity provider", "the reverse proxy", "the notification sink", "the SMTP relay".
- No origin is hardcoded. Base URLs, the OIDC issuer, allowed origins, cookie domain and CSP sources come from configuration.
- Commit only as the repository's configured pseudonymous git identity.

## The infra repo

Deployment, hostnames, secrets, identity-provider users, groups and OIDC clients live in the infra repo, checked out at `../infra`. It is private. Read it for details but never copy private details from it into this repository. An agent working in `../infra` follows that repo's `AGENTS.md`, including its production approval rule. Foyer never creates or deletes members; the infra repo owns them.

## Design ownership

The maintainer writes or approves every main interface: an API between apps, an HTTP API surface, or a Go interface at a seam. Agents draft a new interface in the pull request that implements it and call it out in the PR description. The maintainer approves it or gives feedback in that PR's review; it does not merge until approved.

## Frontend

Both apps share `frontend/packages/ui` (`@foyer/ui`), which wraps UI SDK (`@ui-sdk/svelte`). UI SDK is in beta and changes often, so read the docs of the installed version, not your memory of it. After `mise run install`, before you write or change UI:

1. Follow the skill in `frontend/packages/ui/node_modules/@ui-sdk/core/skills/ui-sdk/SKILL.md`, except its agent-ready and agent test steps: Foyer has no agent bridge.
2. Read `frontend/packages/ui/node_modules/@ui-sdk/svelte/docs/llms.txt`, then only the pages it lists for the parts you use.

Style with the theme's tokens in `frontend/packages/ui/src/theme.css`. Put a default wanted everywhere in a thin wrapper in `@foyer/ui`. Under the apps' Content-Security-Policy, inline scripts and `style` attributes in markup don't work.

## Vocabulary

Use the terms in `GLOSSARY.md`.

## GitHub CLI

Run every `gh` command for this repository as the pseudonymous account: prefix it with `GH_CONFIG_DIR=$HOME/.config/gh-legendpak`. Check `gh api user` returns `legendpak` before creating anything on GitHub.
