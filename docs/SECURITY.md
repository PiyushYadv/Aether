# Security

Basic, explainable controls. Each one lists the test that proves it.

## What is protected

| Asset | Where it lives | Protection |
|---|---|---|
| Session token | Browser cookie `aether_session` | HttpOnly (JavaScript cannot read it), SameSite=Lax, Secure outside development, 7-day sliding expiry. The database stores only its SHA-256 hash. Test: `TestSessionCookieIsHardenedAndStoredHashed` |
| GitHub access/refresh tokens | `github_tokens` table | AES-256-GCM with the user ID as additional data, so a token copied to another user's row does not decrypt. Never sent to the browser. Test: `TestGitHubOAuthFlow` |
| Encryption key | `AETHER_ENCRYPTION_KEY` env var | Never in the database or in Git (`.env` is git-ignored). |
| Projects | `projects` table | Every query includes `owner_id`. Another user's project is 404, so IDs cannot be probed. Test: `TestProjectsArePrivateToTheirOwner` |

## Threats and controls

| Threat | Control | Test |
|---|---|---|
| Stolen database dump reveals sessions | Only token hashes are stored | `TestSessionCookieIsHardenedAndStoredHashed` |
| Login CSRF (attacker finishes their own GitHub login in your browser) | `state` must match the value in this browser's encrypted cookie | `TestGitHubOAuthFlow` |
| Stolen authorization code | PKCE: redeeming the code needs the verifier, which never leaves the server side | `TestGitHubOAuthFlow` (fake GitHub checks the challenge) |
| Tampered or replayed sign-in state | AES-GCM authentication rejects any change; the cookie is cleared after one use; 10-minute expiry inside the encrypted payload | `TestOAuthStateCookieIsEncryptedAndTamperProof`, `TestGitHubOAuthFlow` |
| Open redirect after sign-in (`next=https://evil`) | Only same-site relative paths are allowed | `TestSafeNext` |
| CSRF on API writes | SameSite=Lax cookie, plus POST/PATCH/DELETE rejected when `Origin` is another site or `Sec-Fetch-Site` is cross-site | `TestCrossOriginMutationRejected` |
| Reading or changing someone else's project | `owner_id` in every query, 404 for non-owners | `TestProjectsArePrivateToTheirOwner` |
| Brute force or abuse of sign-in | 30 requests/min per IP on `/auth/*`, 600/min per user elsewhere, `429` + `Retry-After` | `TestRateLimitOnAuthRoutes` |
| Malformed or malicious input | Strict JSON (unknown fields → 400, 1 MiB limit), allow-list regexes, no `..` in paths, DB `CHECK` constraints as a second line | `TestProjectInputValidation`, `validate_test.go` |
| Dev login left on in production | Config refuses `AUTH_DEV_LOGIN=true` unless `AETHER_ENV=development`; the route is not even registered otherwise | config validation |
| Untrusted repository code | Tests and builds run on GitHub's runners, never in Aether. Aether only reads run results. | design; `sync.go` only calls read endpoints |
| Workflow injection through project settings | Values are JSON-quoted into the YAML; the test command must be one line without `${{ }}` | `TestWorkflowQuotesUserValues`, `TestValidTestCommand`, actionlint |
| Failed tests reaching production | `build` job `needs: test`; Aether never moves `failed` forward and only records success when GitHub says `success` | `TestWorkflowStructure`, `TestBuildsBecomeDeployments` (mutation-checked) |
| Over-broad CI permissions | Workflow default `contents: read`; only the build job gets `packages: write` | `TestWorkflowStructure` |
| Token used after it expired | Refreshed under `SELECT … FOR UPDATE` (refresh tokens are single-use); new pair stored encrypted | `TestExpiredTokenIsRefreshed` |
| Container escape / privilege | API image is distroless, runs as non-root (uid 65532), no shell | `backend/Dockerfile` |

## Rules for later steps (from the plan)

- No secret values in the GitOps repository (S3).
- Aether's Kubernetes access is read-only (pods, logs, events, Argo CD Applications); only Argo CD
  changes the cluster (S3).
- Nothing is created on a paid cloud service without explicit approval (S6).

## Known limits (accepted for this project)

- Rate-limit counters are per process; with several API replicas each counts separately.
- No secret management for application environment variables (out of scope for the simplified version).
- No audit log; Git history of the GitOps repo will be the record of what was deployed (from S3).
