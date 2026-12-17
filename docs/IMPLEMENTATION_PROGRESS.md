# Implementation Progress

Only things that were implemented **and** verified are marked done. "Verified by" says how.
Plan: [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md). The larger original design is saved in
[archive/](archive/README.md) and on the `full-version` branch.

| Step | Status |
|---|---|
| S1. Simplify the foundation | ✅ 2026-12-17 |
| S2. CI (example app, workflow, GitHub poller, deployment history) | ✅ 2026-12-17, verified live on GitHub |
| S3. CD with GitOps (Kind, Argo CD, Helm chart, rollout watching) | 🔜 next |
| S4. Operate (status, logs, rollback, health checks) | 🔜 |
| S5. Monitor (Prometheus, Grafana) | 🔜 |
| S6. Cloud with Terraform (optional, approval required) | 🔜 |
| S7. Polish | 🔜 |

## S2. CI ✅

| Item | Status | Verified by |
|---|---|---|
| `examples/hello-go`: Go service with `/` and `/healthz`, tests, multi-stage distroless Dockerfile | ✅ | `go test` (3 tests); `docker build` (14 MB image) and `curl` of both endpoints on the running container; CI job added |
| Workflow generator: `test` job, then `build` (`needs: test`) pushing `ghcr.io/<owner>/<repo>:<sha>` | ✅ | `workflow_test.go` (structure, build needs test, only build may write packages, user values stay quoted and cannot add keys); `actionlint` 1.7.7 on a normal and a deliberately tricky rendering: no problems |
| Project `test_command` setting, validated (one line, no `${{ }}`) | ✅ | `TestValidTestCommand`, `TestWorkflowEndpoint` |
| GitHub Actions API client | ✅ | `TestActionsClient` against an httptest server (auth header, branch filter, 401/404 handling) |
| Poller: background loop every `SYNC_INTERVAL` (20 s) + "Check now" | ✅ against a fake GitHub API | `TestBuildsBecomeDeployments`: ignores old runs, other events and branches; in-progress run → `building`; success → `built`; test failure → `failed` "Tests failed…"; cancelled → `failed`; idempotent on repeat; re-run on GitHub = new deployment, the failed attempt stays failed. `TestBuildingDeploymentsAreNotForgotten`, `TestBackgroundSync`. Mutation check: treating any finished run as success makes the test fail. |
| Problems shown in plain words, not hidden (no GitHub sign-in, workflow missing, GitHub unreachable) | ✅ | `TestSyncProblemsAreShown`; browser: dev account sees "Sign in with GitHub so Aether can read this repository's builds." |
| Expired GitHub token refreshed once under a row lock, stored encrypted | ✅ | `TestExpiredTokenIsRefreshed` |
| Deployments private to the project owner | ✅ | `TestDeploymentsArePrivate` |
| Dashboard: deployment history (status, commit, author, measured duration, failure reason, link to GitHub logs), sync status, "Check now", workflow panel with Copy and Download | ✅ | `deployments-card.test.tsx` (rendering with fixture data), production build, lint, `tsc`; browser walkthrough of the dev-account path. Copy is blocked by the embedded browser's clipboard policy; the fallback message showed, and Download was added. |
| **Live run against real GitHub** | ✅ 2026-12-17 | See "Live check" below |

### Live check (real GitHub, 2026-12-17)

Repository `PiyushYadv/hello-go` (public), GitHub App with Actions read and Contents read/write,
Aether running locally with `docker compose`.

| Step | Result |
|---|---|
| Sign in with GitHub | Signed in as the real account; the stored access token is ciphertext (no `ghu_` text in the column), with a refresh token |
| "Check now" before the workflow existed | Real GitHub 404, shown as "GitHub can't find .github/workflows/aether.yml…" |
| Push `2492ee2` (adds the generated workflow) | Background poller recorded the run 26 s after the push; dashboard showed **Building**; `test` and `build` succeeded; Aether moved it to **Built**. Build time 86 s (GitHub timestamps). Image `ghcr.io/piyushyadv/hello-go:2492ee2…` is publicly pullable. |
| Push `886c84a` (test broken on purpose) | `test` failed, GitHub skipped `build`; Aether recorded **Failed**, "Tests failed, so no image was built. Nothing was deployed." (24 s). No image exists for that SHA. |
| Push `a694772` (revert) | **Built** (75 s), image pullable |
| API log during the check | No warnings or errors |

Note: a failed deployment row still stores the image name it would have had; the dashboard does
not show it, and S3 only deploys `built` rows.

### Test totals (last run)

- Go: 7 unit-test packages + 21 integration tests against real PostgreSQL 17, all passing with `-race`.
- Frontend: 21 tests in 4 files, all passing.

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

At the end of S1: 15 integration tests and 15 frontend tests, all passing.
