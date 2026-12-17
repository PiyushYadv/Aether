# Implementation Progress

Only things that were implemented **and** verified are marked done. "Verified by" says how.
Plan: [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md). The larger original design is saved in
[archive/](archive/README.md) and on the `full-version` branch.

| Step | Status |
|---|---|
| S1. Simplify the foundation | ✅ 2026-12-17 |
| S2. CI (example app, workflow, GitHub poller, deployment history) | 🔜 next |
| S3. CD with GitOps (Kind, Argo CD, Helm chart, rollout watching) | 🔜 |
| S4. Operate (status, logs, rollback, health checks) | 🔜 |
| S5. Monitor (Prometheus, Grafana) | 🔜 |
| S6. Cloud with Terraform (optional, approval required) | 🔜 |
| S7. Polish | 🔜 |

## S1. Simplify the foundation ✅

Started from Phase 1 of the larger design and removed workspaces, members and roles, the three
environments per project, encrypted variables, the audit log, the Asynq worker and Redis.

| Item | Status | Verified by |
|---|---|---|
| One Go binary + PostgreSQL; Docker Compose with 3 containers (postgres, api, web) | ✅ | `docker compose --profile app up --build --wait`: all healthy; `/readyz` → `{"postgres":"ok"}` |
| Schema: users, github_tokens, sessions, projects (one migration) | ✅ | `TestMigrationsAreIdempotent`; CI checks `sqlc diff` |
| GitHub sign-in with `state` + PKCE, state kept in an AES-GCM encrypted HttpOnly cookie (no Redis) | ✅ code, ⚠️ not yet run against real GitHub | `TestGitHubOAuthFlow` (fake GitHub that checks PKCE; login CSRF and replay rejected), `TestOAuthStateCookieIsEncryptedAndTamperProof`, `TestOAuthClient`. A live check needs your GitHub App credentials. |
| GitHub token encrypted at rest | ✅ | `TestGitHubOAuthFlow` checks the stored bytes contain no `ghu_` token |
| Development login (guarded) | ✅ | `TestDevLogin`; browser |
| Server-side sessions, logout, sliding expiry, hourly cleanup loop | ✅ | `TestSessionCookieIsHardenedAndStoredHashed`, `TestLogoutRevokesSession`, `TestExpiredSessionCleanup`; API log shows `expired sessions removed` at start-up |
| Projects owned by one user (create, list, get, edit, delete), Kubernetes namespace per project | ✅ | `TestProjectLifecycle`, `TestProjectInputValidation`, unit tests; browser |
| Ownership: another user's project is "not found" | ✅ | `TestProjectsArePrivateToTheirOwner` (GET/PATCH/DELETE by non-owner → 404, project unchanged). Mutation check: removing the `owner_id` condition from the SQL makes it fail. Browser: bob opening alice's project URL sees "Not found". |
| In-memory rate limiting (per IP on sign-in, per user on the API) | ✅ | `TestRateLimitOnAuthRoutes`, `ratelimit` unit test (window reset, sweeping old keys) |
| Origin/CSRF check, strict JSON decoding, security headers | ✅ | `TestCrossOriginMutationRejected`, `TestProjectInputValidation`, `TestHealthAndReadiness` |
| Deployment status rules (building → deploying → healthy / failed) | ✅ pure logic | `state_test.go`, 100% coverage. Used from S2. |
| OpenAPI spec matches the router | ✅ | `TestOpenAPIMatchesRouter` |
| Dashboard: landing, sign-in, overview, new project, project page (settings, edit, delete) | ✅ | Production build, ESLint, `tsc`, 15 Vitest tests; browser walkthrough: sign-in, server validation error shown next to the field, create, edit, cross-user 404 |
| CI workflow for this repository | ✅ written, ⚠️ not yet run on GitHub | Each step runs locally; it runs on GitHub once the repository is pushed |

**Bug found during the browser check and fixed:** saving the edit dialog failed with
"Unknown field id" because the form sent the whole project object and the API rejects unknown
fields. The form now sends only editable fields. A component test checks the exact payload keys.

### Test totals (last run)

- Go: 7 unit-test packages + 15 integration tests against real PostgreSQL 17, all passing with `-race`.
- Frontend: 15 tests in 3 files, all passing.

### Deliberately not shown yet

The project page's **Deployments** card shows "Not deployed yet". There is no deployment data
until S2, and the dashboard never shows made-up numbers.
