# Implementation Progress

Only things that were implemented **and** verified are marked done. "Verified" says how.

## Phase 1: Foundation ✅ (2026-12-17)

| Item | Status | Verified by |
|---|---|---|
| Monorepo layout, Makefile, `.env.example`, Docker Compose | ✅ | `make up`, `docker compose --profile app up --build --wait`: all 5 containers healthy |
| Go API (chi) with structured logging, request IDs, recovery, security headers, graceful shutdown | ✅ | Integration tests; manual SIGTERM |
| Go worker (Asynq) with periodic expired-session cleanup | ✅ | `TestCleanupSessionsJob` (runs twice: idempotent); task enqueued against the containerized worker and processed (`expired sessions removed` in logs) |
| PostgreSQL schema, goose migrations under advisory lock, sqlc queries | ✅ | `TestMigrationsAreIdempotent`; CI checks `sqlc diff` |
| GitHub sign-in (OAuth with state cookie + PKCE) | ✅ code, ⚠️ not yet run against real GitHub | `TestGitHubOAuthFlow` (fake GitHub that checks PKCE), `TestOAuthClient` (real HTTP client vs. httptest server). Needs your GitHub App credentials for a live check. |
| Development login (guarded) | ✅ | Integration tests; browser |
| Server-side sessions, logout, sliding expiry | ✅ | `TestSessionCookieIsHardenedAndStoredHashed`, `TestLogoutRevokesSession` |
| Personal and team workspaces; owner/developer/viewer roles | ✅ | `TestRolePolicy`, `TestRoleEnforcement`, `TestPersonalWorkspaceRules`; browser (viewer sees read-only UI) |
| Tenant isolation | ✅ | `TestWorkspaceIsolation`; browser (other user's project → "Not found", all API calls 404) |
| Projects with three environments, namespace naming, validation | ✅ | `TestProjectLifecycle`, `TestProjectInputValidation`, unit tests; browser |
| Environment configuration (branch, CPU/memory, replicas, auto-deploy) | ✅ | Integration + browser (invalid min>max shows field error; valid save persists) |
| Encrypted variables, write-only secrets | ✅ | `TestSecretVariablesAreWriteOnlyAndEncrypted`; browser network response shows `value: null` |
| Audit log (transactional) with keyset pagination | ✅ | `TestAuditTrail`; browser |
| Rate limiting, Origin/CSRF check | ✅ | `TestRateLimitOnAuthRoutes`, `TestCrossOriginMutationRejected` |
| OpenAPI spec kept in sync with router | ✅ | `TestOpenAPIMatchesRouter` |
| Deployment state machine (pure logic) | ✅ | 9 table-driven tests, 96.7% coverage |
| Next.js dashboard: landing, sign-in, workspace overview, repository import, project overview, environment configuration, workspace settings (general, members, audit) | ✅ | Production build, ESLint, `tsc`, 17 Vitest tests, manual walkthrough in a browser (desktop + 375 px mobile) |
| CI workflow for this repository | ✅ written, ⚠️ not yet run on GitHub | Each step was run locally; it runs on GitHub once the repo is pushed |

### Test totals (last run)

- Go: 7 unit-test packages + 18 integration tests against real PostgreSQL 17 and Redis 7.4, all passing with `-race`.
- Frontend: 17 tests in 4 files, all passing.

### Not in Phase 1 (deliberately)

Pages that need deployment data (deployment history and details, live logs, metrics,
infrastructure, security reports) are **not built yet** rather than shown with placeholder data.
They arrive with the phases that produce real data. The project overview shows an honest
"Not deployed yet" state.

## Phase 2: CI pipeline 🔜

Needs from you: GitHub App (App ID, private key, webhook secret, client ID/secret), a webhook
tunnel (smee.io / cloudflared / ngrok), and a test repository. See
[IMPLEMENTATION_PLAN.md §3](IMPLEMENTATION_PLAN.md#3-external-credentials-and-manual-setup).

## Phases 3–7 🔜

See [IMPLEMENTATION_PLAN.md §8](IMPLEMENTATION_PLAN.md#8-phases-and-order-of-work).
