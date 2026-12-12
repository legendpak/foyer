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

## Vocabulary

Use the terms in `GLOSSARY.md`.

## GitHub CLI

Run every `gh` command for this repository as the pseudonymous account: prefix it with `GH_CONFIG_DIR=$HOME/.config/gh-legendpak`. Check `gh api user` returns `legendpak` before creating anything on GitHub.
