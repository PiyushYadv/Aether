# Implementation Progress

Only things that were implemented **and** verified are marked done. "Verified by" says how.
Plan: [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md). The larger original design is saved in
[archive/](archive/README.md) and on the `full-version` branch.

| Step | Status |
|---|---|
| S1. Simplify the foundation | ✅ 2026-12-17 |
| S2. CI (example app, workflow, GitHub poller, deployment history) | ✅ 2026-12-17, verified live on GitHub |
| S3. CD with GitOps (Kind, Argo CD, Helm chart, rollout watching) | ✅ 2026-12-17, verified live |
| S4. Operate (pod status, logs, rollback) | ✅ 2026-12-17, verified live |
| S5. Monitor (Prometheus, Grafana) | ✅ 2026-12-17, verified live |
| S6. Cloud with Terraform (optional, approval required) | ✅ 2026-12-17, written and checked offline; **not applied** (owner's decision: no paid resources) |
| S7. Polish (README, screenshots, demo script, review) | ✅ 2026-12-17 |

## S7. Polish ✅

| Item | Status | Verified by |
|---|---|---|
| README rewritten for the finished project: what it does, screenshots, measured numbers (each from a live check below), stack, run steps | ✅ | review against this file |
| Real screenshots (`docs/screenshots/`) of the running app and Grafana, taken with headless Chrome against local data | ✅ | images reviewed; the rollback dialog was opened and closed, never confirmed |
| 2-minute demo script with recovery steps ([DEMO.md](DEMO.md)) | ✅ | written against the live app |
| Outdated status text removed from all docs | ✅ | search for old step ranges and "later step" |
| UI fix found in the screenshots: "Roll back" and the build-logs link touched; now stacked, link renamed "Build logs" (pod logs are a different thing) | ✅ | `deployments-card.test.tsx`; screenshot |
| Grafana fix found in the screenshots: count panels (restarts, ready replicas) had a 0–100 axis with decimals | ✅ | screenshot |
| Secret scan of the whole Git history | ✅ | gitleaks 8.30.0: 8 commits, no leaks |
| Dependency vulnerabilities | ✅ | `govulncheck` found 20 reachable Go standard-library issues in Go 1.26.5; toolchain and Docker images pinned to Go 1.26.12, now "No vulnerabilities found" (backend and example). `pnpm audit --prod`: none |

The example app's Dockerfile now uses Go 1.26.12 (was 1.24, which no longer gets fixes). The
copy in the `PiyushYadv/hello-go` repository still has the old one until it is pushed there.

## S6. Cloud with Terraform ✅ (not applied)

| Item | Status | Verified by |
|---|---|---|
| Terraform for AWS: VPC (2 zones, private nodes, one NAT gateway), EKS 1.37, 2 × t3.medium managed nodes with encrypted gp3 disks, KMS for Secrets, audit log (7 days), AWS budget alerts | ✅ written | `terraform validate`; `tflint` with AWS rules (shown to catch a planted problem); `terraform test` plans everything against a mocked AWS provider: 3 runs pass |
| Safety rules in the variables: API reachable only from given CIDRs (`0.0.0.0/0` refused), budget email required, 1–3 nodes | ✅ | `terraform test` |
| Module defaults checked by reading the module source: `disk_size` is ignored with the module's launch template (disk set explicitly); log types and retention cut to save CloudWatch cost | ✅ | review of `terraform-aws-modules/eks` 21.30.2 |
| Cost estimate from AWS price pages: about $0.24/hour, ~$175/month in us-east-1 | ✅ | [CLOUD.md](CLOUD.md) with sources |
| `cluster-up.sh` and `monitoring-up.sh` take `KUBE_CONTEXT`, so the same scripts set up EKS | ✅ | re-run on Kind; refuse an unreachable context |
| `make tf-check` and a CI job `terraform` (no AWS credentials) | ✅ | ran locally |
| `terraform plan` / `apply` against AWS | ❌ not run | needs AWS credentials and the owner's go-ahead; nothing exists in AWS |

## S5. Monitor ✅

| Item | Status | Verified by |
|---|---|---|
| kube-prometheus-stack 96.5.0 in Kind (`make monitoring-up`): Prometheus (15 s scrape, 2 days kept), kube-state-metrics, operator, Grafana. No Alertmanager, node-exporter or default rules; Kind's unscrapable control-plane targets off | ✅ | live: all pods Running; Prometheus peak 393 MiB, Grafana ~255 MiB |
| Aether reads Prometheus through the Kubernetes API's service proxy with its read-only token; Role allows `get` on one Service's proxy only | ✅ | live: query 200; Grafana Service, another port name, POST, Secrets → 403 |
| `GET /projects/{id}/metrics?range=15m\|1h\|6h\|24h`: busiest pod's CPU (millicores) and memory (MiB), restarts per step, CPU request and memory limit; says plainly when Prometheus is missing | ✅ | `TestMetrics`, `TestMetricsUnavailable`, unit tests in `internal/metrics`; live |
| Restarts counted exactly from the counter's step-to-step differences (no `increase()` extrapolation) | ✅ | `TestIncreases` |
| Dashboard "Resource use" card: three charts (plain SVG, one axis each, dashed request/limit line, crosshair tooltip), range buttons, table view with the same numbers, states for missing Prometheus / no data / stale data | ✅ | `metrics-card.test.tsx` (7); browser |
| Grafana dashboard "Aether apps" (CPU, memory, restarts, ready replicas per pod; app picker), random admin password in a cluster Secret, no anonymous access, no usage reporting | ✅ | live: dashboard found by the API, panel query returns data, anonymous → 401 |

### Live check (2026-12-17)

| Step | Result |
|---|---|
| Idle `hello-go` (`f1822a8`) | CPU 1–2.5m, memory 5.3–5.7 MiB; request 250m and limit 256 MiB read from kube-state-metrics |
| 17,400 requests in 90 s (16 in parallel, through `kubectl port-forward`) | CPU rose to 177m at 17:43:00 and fell back to 1.2m within a minute; memory 15–16 MiB. Prometheus' own maximum for the same window: 176.7m |
| Range buttons, tooltip, table view | all show the same numbers |
| Grafana | at first OOM-killed at the 256 MiB limit chosen up front (it uses ~255 MiB while building its search index); limit raised to 512 MiB after measuring, no restarts since |

Not checked live: a crash-looping container in the restarts chart (unit and integration tests
only; the demo app has no way to crash on purpose).

### Test totals (last run)

- Go: 9 unit-test packages + 35 integration tests against real PostgreSQL 17, all passing with `-race`.
- Frontend: 36 tests in 6 files, all passing.

## S4. Operate ✅

| Item | Status | Verified by |
|---|---|---|
| Health checks: readiness and liveness probes on the project's health path | ✅ (in the chart since S3) | live rollouts; a pod that never passes readiness fails the rollout |
| `GET /projects/{id}/status`: Deployment replicas and pods, read live from Kubernetes; says plainly when there is no cluster or it is unreachable | ✅ | `TestPodStatusAndLogs`, `TestStatusWithoutCluster`; live |
| `GET /projects/{id}/pods/{pod}/logs`: last N lines (10–1000, default 200, ≤ 256 KiB) from the Kubernetes API, optionally of the container before its last restart; only this project's pods | ✅ | `TestPodStatusAndLogs` (other pods, bad names, other users → 404), `TestPodLogs` (query sent to Kubernetes); live |
| Rollback: `POST …/deployments/{id}/rollback` commits an earlier healthy image tag; new deployment of kind `rollback` starts at `deploying`, watched like any rollout; stays until the next push | ✅ | `TestRollback` (not to the running version, not to a never-healthy one, one rollout at a time, no redeploy over it, next push deploys), `TestRollbackProblems` (GitHub refuses → 502 and no row; deploys off → 409); live |
| One deploy action per project at a time: Postgres advisory lock in the poller's deploy and in rollback (the S3 unique index stays as a second guard) | ✅ | code review; `TestRollback` "in progress" case |
| Dashboard: "Running in Kubernetes" card (version, ready/up-to-date, pods with state, restarts, last exit), logs dialog (refresh every 5 s, previous container), Roll back button with confirmation, "Rollback to" label | ✅ | `app-status-card.test.tsx` (3), `deployments-card.test.tsx` (+3); browser |
| Example app logs one line per request (not `/healthz`) | ✅ | live logs |

### Live check (2026-12-17)

| Step | Result |
|---|---|
| Status card for `f1822a8` | `connected`, 1 of 1 ready; the logs dialog showed the pod's real startup line |
| Push `5eff5c6` (v2 greeting, request logs) | build → **healthy**; rollout **43 s** (Argo CD synced 34 s after the commit). Before the jitter change: 128 s |
| Three requests through `kubectl port-forward` | all three appeared in the logs view (`GET /`, `GET /`, `GET /missing`) |
| Roll back to `f1822a8` from the dashboard | one Roll back button (on `f1822a8`); confirmation; GitOps commit `7f4bdfb` "Roll back hello-go to f1822a8"; **healthy** after 51 s; the app answered `"Hello from Aether!"`, `version f1822a8…`. Kubernetes reused that version's old ReplicaSet |
| Next polls | no redeploy of v2 over the rollback; no warnings or errors in the API log |

Not checked live: rollback refusals (covered by integration tests) and deleting a project.

At the end of S4: 33 integration tests and 29 frontend tests.

## S3. CD with GitOps ✅

| Item | Status | Verified by |
|---|---|---|
| Local Kind cluster + Argo CD 3.6.6 (chart 10.20.12), `make cluster-up` / `cluster-down` | ✅ | ran the script; all Argo CD pods Running |
| Generic Helm chart (`infrastructure/helm/app`): Deployment + Service, probes, resources, rolling update with `maxUnavailable: 0`, hardened `securityContext` | ✅ | `helm lint`, `helm template` (CI job added); live rollouts |
| GitOps repo layout, `make gitops-init`; ApplicationSet (one app per `apps/<namespace>/`); AppProject limited to `aether-*` namespaces, Deployments and Services | ✅ | ApplicationSet created `aether-hello-go-228530` from Aether's first commit |
| Aether's read-only cluster identity (ServiceAccount + ClusterRole get/list/watch, no Secrets) | ✅ | `kubectl auth can-i --list` as the service account |
| GitHub Contents client (create/update/delete a file in one commit, SHA check) | ✅ | `TestContents` |
| Read-only Kubernetes client (HTTPS GETs, trusts only the cluster CA) | ✅ | `TestClient` (only GETs; 404 handling; other CA refused) |
| Deploy step: newest built image → values.yaml commit → `deploying`; one rollout per project; never older over newer; GitOps problems shown, retried | ✅ | `TestBuiltImagesAreDeployedOneAtATime`, `TestOlderBuildsAreNotDeployedOverNewerOnes`, `TestGitOpsWriteProblemsAreShown`, `TestNoDeploysWithoutClusterAccess`, `TestValues` |
| Rollout watcher (every 5 s): healthy / failed with reason / timeout | ✅ | `TestEvaluate` (18 cases), `TestFailedRolloutsAreExplained`, `TestRolloutTimeout`; live |
| Deleting a project removes its app (or refuses, keeping the project) | ✅ | `TestDeletingAProjectRemovesItsApp`; not yet done live |
| Dashboard: Deploying/Healthy states, "Running now", GitOps commit link, rollout time, "deploys off" notice, `make app-forward` hint | ✅ | `deployments-card.test.tsx` (4 tests); browser |
| Workflow builds amd64 + arm64; example Dockerfile cross-compiles and uses a numeric non-root user | ✅ | `TestWorkflowStructure`; `docker buildx` for both platforms; live |

### Live check (2026-12-17, Kind on Apple Silicon)

| Commit | What happened | Aether |
|---|---|---|
| `a694772` | Committed as GitOps `355068a` once the GitHub App was installed on `aether-gitops` (before that: 403, shown as "can't write to the GitOps repository", build stayed **built**). Pod: `ImagePullBackOff`, the image was amd64-only | **failed** after 143 s. The message then said "Is the package public?", which was wrong; fixed to name the CPU-type problem |
| `58c60f1` | Workflow now builds amd64 + arm64; image pulled. Container refused: `runAsNonRoot` with a non-numeric `USER nonroot` | **failed** after 168 s with the kubelet's reason; message now says to use `USER 65532:65532` |
| `f1822a8` | Numeric user (first checked by running the image through the chart in a scratch namespace) | **healthy**. Build 91 s, waited 14 s for Aether's next poll, rollout 128 s. `curl` through `kubectl port-forward` returned `{"message":"Hello from Aether!","version":"f1822a8…"}` |

The 128 s rollout was almost all Argo CD noticing the commit (119 s); the pod was ready 7 s after
the sync. The chart's default 60 s reconciliation jitter was then set to 0; the next deploy (S4) took 43 s.

During the failed rollouts the earlier failed pods stayed (there was never a healthy version
before `f1822a8`), and nothing else in the cluster was affected.

At the end of S3: 29 integration tests and 23 frontend tests.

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
not show it, and only `built` rows are deployed.

At the end of S2: 21 integration tests and 21 frontend tests.

## S1. Simplify the foundation ✅

Started from Phase 1 of the larger design and removed workspaces, members and roles, the three
environments per project, encrypted variables, the audit log, the Asynq worker and Redis.

| Item | Status | Verified by |
|---|---|---|
| One Go binary + PostgreSQL; Docker Compose with 3 containers (postgres, api, web) | ✅ | `docker compose --profile app up --build --wait`: all healthy; `/readyz` → `{"postgres":"ok"}` |
| Schema: users, github_tokens, sessions, projects (one migration) | ✅ | `TestMigrationsAreIdempotent`; CI checks `sqlc diff` |
| GitHub sign-in with `state` + PKCE, state kept in an AES-GCM encrypted HttpOnly cookie (no Redis) | ✅ code; run against real GitHub in S2 | `TestGitHubOAuthFlow` (fake GitHub that checks PKCE; login CSRF and replay rejected), `TestOAuthStateCookieIsEncryptedAndTamperProof`, `TestOAuthClient`. A live check needs your GitHub App credentials. |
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
