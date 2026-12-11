# Checking Media password strength in Go

Research for issue #5, December 2026. Question: when a **Member** sets their **Media password** during **Onboarding**, how should the Go backend decide it is "strong", with no composition rules? The backend never stores the password; it passes it to the media server's admin API. The browser can give early feedback, but the Go backend has the final say.

## TL;DR

1. **Use NIST SP 800-63B-4 as the policy.** Require at least **15 characters**, counted in Unicode code points, because this password is a single-factor login. Accept at least 64. No composition rules. Check the **whole** password against a blocklist, tell the user why it was rejected, and give guidance.
2. **Server-side order:** length → local blocklist and context words → zxcvbn-style guess estimate → HIBP range lookup with `Add-Padding: true`. If HIBP cannot be reached, **fail open**: the local checks already meet NIST's blocklist SHALL.
3. **Library:** `github.com/trustelem/zxcvbn` (MIT, a faithful port of zxcvbn 4.4.2, ~47k-entry password list, about +3.1 MB to a stripped binary). Stable, not actively developed. **Cap the length you score**: 1,000 characters took 7.5 s.
4. **Browser:** a self-hosted `@zxcvbn-ts/*` bundle works under `script-src 'self'`, or the browser calls a small check endpoint on the Go backend under `connect-src 'self'`.

## 1. NIST SP 800-63B, Revision 4

SP 800-63B-4 was published final on 31 July 2025 and supersedes the 2020 edition; no newer revision or errata as of December 2026 ([CSRC](https://csrc.nist.gov/pubs/sp/800/63/b/4/final)). Normative text in §3.1.1 ([authenticators](https://pages.nist.gov/800-63-4/sp800-63b/authenticators/)); quotes are verbatim.

| Topic | Requirement |
|---|---|
| Minimum length | "Verifiers and CSPs **SHALL** require passwords that are used as a single-factor authentication mechanism to be a minimum of 15 characters in length." (At least 8 when only used within MFA.) |
| Maximum length | "Verifiers and CSPs **SHOULD** permit a maximum password length of at least 64 characters." |
| Character set | Printing ASCII and space SHOULD be accepted, Unicode SHOULD be accepted. "Each Unicode code point **SHALL** be counted as a single character when evaluating password length." NFC normalization SHOULD be applied. |
| Composition | "Verifiers and CSPs **SHALL NOT** impose other composition rules (e.g., requiring mixtures of different character types) for passwords." |
| Blocklist | "verifiers **SHALL** compare the prospective secret against a blocklist that contains known commonly used, expected, or compromised passwords. The entire password **SHALL** be subject to comparison, not substrings or words that might be contained therein." Includes "Context-specific words, such as the name of the service, the username, and derivatives thereof". |
| Blocklist size | "Excessively large blocklists are of little incremental security benefit because the blocklist is used to defend against online attacks, which are already limited by the throttling requirements described in Sec. 3.2.2." |
| On rejection | The CSP "**SHALL** require the subscriber to select a different secret and **SHALL** provide the reason for rejection." |
| Guidance | "Verifiers **SHALL** offer guidance to the subscriber to help the subscriber choose a strong password." No particular meter required. |
| Other | No forced periodic changes, no hints, no security questions; password managers and autofill SHALL be allowed, paste SHOULD be; the full password SHALL be verified. |

Appendix A ([passwords](https://pages.nist.gov/800-63-4/sp800-63b/passwords/)): length is "a primary factor", complexity rules "significantly increase user frustration", blocklists, rate limiting and hashing are "more effective"; very long passwords "could require excessive processing time".

**Here:** the media server is the verifier (it stores the hash and throttles sign-in). Foyer's backend is the enrolment gate: it enforces length, runs the blocklist, gives reasons and guidance. A zxcvbn threshold is not a composition rule: it rejects *guessable* passwords and demands no character mix. Word rejections as "easy to guess because …", never "add a symbol". 15 characters, because this is the only factor for that sign-in.

## 2. Breached-password checks

### HIBP Pwned Passwords range API

Sources: [API v3](https://haveibeenpwned.com/API/v3), [terms](https://haveibeenpwned.com/TermsOfUse), [overview](https://haveibeenpwned.com/Passwords).

- **k-anonymity:** `GET https://api.pwnedpasswords.com/range/{first 5 SHA-1 hex}` returns suffixes with counts; the client matches its own. Only 20 bits of the hash leave the server.
- **Padding:** `Add-Padding: true` pads to a random 800–1,000 records; padded entries have count 0 and are discarded. A test request returned padded rows and `cache-control: no-store`.
- **Rate limits:** "There is no rate limit on the Pwned Passwords API." No key. Send a generic User-Agent.
- **Licence:** "there is no licencing or attribution requirements on the Pwned Passwords API"; usable "for any lawful purpose, including within commercial products" (terms §1.3(c)).
- **Availability:** served through Cloudflare, but **no SLA** (terms §9.1.2).

### Offline list instead

- **Full corpus:** the official [downloader](https://github.com/HaveIBeenPwned/PwnedPasswordsDownloader) (BSD-3-Clause, .NET) fetches every range with MD5 checks and incremental ETag updates. A multi-gigabyte dataset needing a refresh job and an index: heavy for a small service. (Exact size not confirmed from primary sources.)
- **Trimmed list:** per NIST, large lists add little against online attack. zxcvbn's built-in ~47k list plus context words covers the online-guessing threat behind a throttled sign-in.

### Privacy, availability, fail-open vs fail-closed

| | Range API (from the backend) | Offline list |
|---|---|---|
| Data leaving the host | 5 hex chars of SHA-1 and the server's IP | Nothing |
| Coverage | Full, current | As of last refresh |
| Cost | One HTTPS call | Storage, refresh job, index |
| Failure | Network or HIBP outage | None at runtime |

**Fail open** on the HIBP step only, after the local checks pass: the local list meets NIST's SHALL, the real attack is online guessing which the media server throttles, and failing closed would block onboarding whenever a no-SLA third party is down. Timeout of about 2–3 s, log the skip, optionally re-check later. Do the lookup from the backend, not the browser: it is the authority, `connect-src` stays `'self'`, and members' IPs are not linked to hash prefixes.

## 3. Go strength-scoring libraries

From the Go module proxy, GitHub API and module zips. Binary cost measured with a one-call program, Go 1.27.5, linux/arm64, `-ldflags='-s -w'`, baseline 1,573,024 bytes.

| Module | Latest (date) | Status | Licence | Dictionaries | Δ size | Notes |
|---|---|---|---|---|---|---|
| [`trustelem/zxcvbn`](https://github.com/trustelem/zxcvbn) | v1.0.1 (2019-01-24) | Not archived, last push 2024-04 | MIT | passwords 47,023; English 100,000; surnames 88,799; TV/film 39,070; names | **+3.15 MB** | "100% compatible" with zxcvbn 4.4.2. No feedback strings. Takes context words. |
| [`eljamo/zxcvbn`](https://github.com/eljamo/zxcvbn) | v1.1.0 (2026-07-22) | Active, new, no adoption yet | MIT | Same | +3.15 MB (+1.70 MB without dictionaries) | Fork of trustelem with year and l33t fixes; adds `dlclark/regexp2`. |
| [`ccojocar/zxcvbn-go`](https://github.com/ccojocar/zxcvbn-go) | v1.0.4 (2025-04-08) | Maintained, used by gosec | MIT | Older, smaller lists (passwords 7,141) | +1.77 MB | Returns entropy bits, not guesses. |
| [`nbutton23/zxcvbn-go`](https://github.com/nbutton23/zxcvbn-go) | 2021 pseudo-version | **Archived** | MIT | Same as ccojocar | +1.77 MB | Superseded. |
| [`wagslane/go-password-validator`](https://github.com/wagslane/go-password-validator) | v0.3.0 (2021) | — | — | None | small | Charset × length "entropy": effectively a composition rule. Poor fit. |

**Spot checks with trustelem** (context words `mediaserver`, `alice`):

| Input | Score | log10(guesses) |
|---|---|---|
| `aaaaaaaaaaaaaaa` | 0 | 2.3 |
| `password1234567` | 1 | 4.2 |
| `qwertyuiopasdfg` | 1 | 4.8 |
| `mediaserver2026` | 1 | 5.9 (4 / 10.5 without context words) |
| `alice-mediaserver` | 3 | 8.0 |
| `ilovemydog2026!` | 4 | 13.7 |
| `correct horse battery staple` | 4 | 20.3 |

All are 15+ characters; the first four are trivially guessable. Context words **must** be passed, and two joined context words still reach score 3, so add a whole-password context check too.

**Cost:** typical inputs score in 60–250 µs; 100 characters 12 ms, 255 characters 149 ms, **1,000 characters 7.5 s**. Cap before scoring; 64–128 code points keeps it under about 50 ms.

**Threshold:** score 3 ≈ 10⁸ guesses, score 4 ≈ 10¹⁰ ([Wheeler, USENIX Security 2016](https://www.usenix.org/conference/usenixsecurity16/technical-sessions/presentation/wheeler); [upstream](https://github.com/dropbox/zxcvbn)). Behind a throttled sign-in, **score ≥ 3** is a reasonable "strong"; 4 rejects many memorable passphrases.

## 4. Browser feedback under a strict CSP

Assuming `default-src 'self'; script-src 'self'; connect-src 'self'`, no `unsafe-eval` or `unsafe-inline`.

1. **Native HTML:** `autocomplete="new-password"` helps password managers generate passwords; `minlength="15"` counts UTF-16 units, so it is a hint; Safari's `passwordrules` can request `minlength: 15`. No script.
2. **Self-hosted zxcvbn-ts:** [`@zxcvbn-ts/core`](https://github.com/zxcvbn-ts/zxcvbn) v4.3.0 (2026-11-14, MIT). No `eval` or `new Function` in the published builds, so it runs under `script-src 'self'`. gzip sizes: core ≈ 38 KB, language-common ≈ 226 KB, language-en ≈ 616 KB; lazy-load on the onboarding page. Has feedback strings. Do **not** enable `@zxcvbn-ts/matcher-pwned`: it calls HIBP from the browser.
3. **Backend check endpoint:** a debounced `POST` under `connect-src 'self'` returning `{ok, reasons[], score}`. Tiny bundle; browser and server never disagree. Rate-limit per session, never log the body, keep it behind the onboarding session.

Options 1 + 3 are the leanest strict-CSP setup. Add 2 only for offline per-keystroke feedback at about 0.9 MB gzipped.

## 5. Recommendation

**Server, in order; stop at the first failure and return a readable reason:**

1. NFC-normalize for measuring (`golang.org/x/text/unicode/norm`), count with `utf8.RuneCountInString`. Require **15 ≤ length ≤ 128**. Reject control characters; allow spaces and printable Unicode. Send the password to the media server **exactly as typed** unless it also normalizes at sign-in.
2. Context blocklist, whole-password, case-insensitive: username, display name, email local part, service and server names, simple derivatives.
3. `trustelem/zxcvbn.PasswordStrength(pw, contextWords)`, require **score ≥ 3**.
4. HIBP range check with padding, generic User-Agent, about 2.5 s timeout, ignore `:0` rows. Reject if count > 0. **Fail open** on error, and log it.
5. Call the media-server admin API. Never log the password.

**Browser:** native attributes plus the backend check endpoint. Word messages as guidance, never as composition demands.

### Trade-offs

- **trustelem vs eljamo:** reference-matching and stable but unmaintained, versus maintained with fixes but a one-person fork. Same API shape: hide it behind a small interface.
- **+3 MB binary** for the embedded dictionaries.
- **HIBP fail-open** favours onboarding availability; a strict deployment can fail closed.
- **HIBP vs offline corpus:** a 20-bit prefix and the server's IP to a no-SLA third party, versus gigabytes and a refresh job.
- **Score 3 vs 4:** 3 accepts memorable passphrases; 4 frustrates users.
- **Length cap 128:** above NIST's 64, bounds scoring cost. Check the media server's own maximum.
