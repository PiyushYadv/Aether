# Aether — Implementation Plan

This is the plan written before any code. It covers the architecture decisions, the credentials and
manual setup needed, the database schema, the API contracts, the deployment state machine, the
security risks, and the order of work. The detailed versions live in the linked documents. This file
is the index and the reasoning behind them.

| Topic | Document |
|---|---|
| System components and module boundaries | [ARCHITECTURE.md](ARCHITECTURE.md) |
| Tables, relationships, indexes | [DATABASE_DESIGN.md](DATABASE_DESIGN.md) |
| HTTP contracts (also `backend/api/openapi.yaml`) | [API_REFERENCE.md](API_REFERENCE.md) |
| Deployment lifecycle and state machine | [DEPLOYMENT_FLOW.md](DEPLOYMENT_FLOW.md) |
| Trust boundaries, threat model | [SECURITY.md](SECURITY.md) |
| Why X and not Y | [TRADE_OFFS.md](TRADE_OFFS.md) |
| What is done and verified | [IMPLEMENTATION_PROGRESS.md](IMPLEMENTATION_PROGRESS.md) |

---

## 1. What Aether is, in one paragraph

A developer signs in with GitHub, picks a repository, and says "deploy this". Aether installs a
GitHub Actions workflow into that repository. On every push, **GitHub's runners** (not Aether) run the
tests, scan for leaked secrets, build a container image, scan it for vulnerabilities, and push it to
GHCR. The workflow then tells Aether "image `ghcr.io/x/y@sha256:…` passed". Aether writes that image
reference into a **GitOps repository**. **Argo CD** notices the commit and makes the Kubernetes cluster
match. Aether watches the cluster through `client-go` (read-only) and reports health, logs and
metrics back to the dashboard over Server-Sent Events. Rolling back means writing an older, known-good
image reference back into Git.

The key property: **Aether never runs untrusted code and never writes Deployments to the cluster
directly.** CI runs on GitHub. Argo CD is the only thing that applies application manifests.

## 2. Architecture decisions

| # | Decision | Why |
|---|---|---|
| ADR-1 | **Modular monolith** in Go: one `api` binary and one `worker` binary built from the same module | One deployable, one database, one transaction boundary. Modules (`auth`, `projects`, `deployments`, …) talk through Go interfaces, so a module can be split out later if there's a reason. Microservices would add network failure modes and distributed transactions with no benefit at this scale. |
| ADR-2 | **PostgreSQL is the source of truth** for users, projects and deployment history; **Git is the source of truth** for what should run in Kubernetes; **Redis is disposable** (jobs, rate limits, OAuth state, pub/sub) | Each kind of state lives where it is strongest. Losing Redis loses in-flight work that can be redone, never history. |
| ADR-3 | **CI runs in GitHub Actions**, not inside Aether | Building a Dockerfile means running arbitrary code. Doing that inside the API server would give every user code execution next to our database credentials. GitHub's runners are isolated, ephemeral and free for public repositories. |
| ADR-4 | **One GitHub App** for sign-in *and* repository access | A GitHub App's user-authorization flow is OAuth, so the same App handles login. Repository access uses short-lived installation tokens scoped to the repositories the user picked, instead of a long-lived personal token with access to everything. Webhooks are configured once on the App. |
| ADR-5 | **Pipeline callbacks are authenticated with GitHub Actions OIDC tokens** (Phase 2) | The workflow asks GitHub for a signed JWT whose claims include the repository and commit. Aether verifies it against GitHub's public keys. No shared secret is stored in the user's repository, and a token from repository A cannot report on repository B. |
| ADR-6 | **Argo CD is the only writer of application workloads** | Aether commits to Git; Argo CD applies. If Aether also patched Deployments, the two would fight (Argo CD would revert Aether's change on its next sync). Aether's Kubernetes role is read-only for workloads. The one exception, Kubernetes Secrets holding user secret values, is a resource the Helm chart only *references* and never manages, so there is no overlap (see ADR-9). |
| ADR-7 | **Asynq on Redis** for background jobs | At-least-once delivery, retries with exponential backoff, unique-task deduplication, scheduled tasks and a web UI, in a library small enough to explain. Kafka or Temporal would be heavier than the problem. Because delivery is at-least-once, every job handler is idempotent and the deployment state machine rejects repeated transitions. |
| ADR-8 | **Server-side sessions** (opaque token in an HttpOnly cookie, SHA-256 hash in PostgreSQL) instead of JWTs | Sessions can be revoked instantly (logout, member removal). The browser never sees a token it can read with JavaScript. |
| ADR-9 | **Secrets are encrypted at rest with AES-256-GCM** in PostgreSQL and materialised as Kubernetes Secrets by Aether at deploy time, never written to Git | Git history is forever; a secret committed once is leaked. Optional AWS path: AWS Secrets Manager plus External Secrets Operator (Phase 6). |
| ADR-10 | **sqlc + pgx** instead of an ORM | SQL is written by hand and reviewed as SQL; sqlc generates type-safe Go from it at build time. No runtime reflection, no hidden N+1 queries. |
| ADR-11 | **Next.js frontend calls the API through a same-origin rewrite** (`/api/*` → Go API) | The session cookie is first-party, so there's no CORS configuration and no token handling in the browser. |
| ADR-12 | **Kind for the local cluster; AWS EKS is optional** (Terraform, Phase 6) | Everything in the MVP is demonstrable on a laptop for free. Nothing paid is provisioned without an explicit go-ahead. |

## 3. External credentials and manual setup

Nothing below is invented or provisioned automatically. Each item is requested when its phase needs it.

| Needed in | What | Who creates it | Used for |
|---|---|---|---|
| Phase 1 (optional) | **GitHub App** client ID and client secret, with callback URL `http://localhost:3000/api/v1/auth/github/callback` | You, at github.com → Settings → Developer settings → GitHub Apps | "Sign in with GitHub". Until it exists, local development uses the **dev login** (enabled only when `AETHER_ENV=development` and `AUTH_DEV_LOGIN=true`). |
| Phase 2 | The same App's **App ID**, a **private key** (`.pem`) and a **webhook secret**; permissions: Contents read & write (for the workflow file and GitOps commits), Workflows write, Actions read, Metadata read, Pull requests none | You | Installation tokens, webhooks, installing the workflow |
| Phase 2 | A **public URL for webhooks** reaching your laptop (smee.io channel, `cloudflared` or `ngrok`) | You pick one | GitHub can't reach `localhost`. A reconciliation poller is the fallback if webhooks are missed. |
| Phase 2 | One **test repository** of yours with the App installed (one of `examples/` pushed to it) | You | The end-to-end demo |
| Phase 3 | A **GitOps repository** (private is fine) with the App installed | You | Desired state that Argo CD watches |
| Phase 3 | `kind`, `helm`, `argocd` CLI installed locally | You (`brew install kind helm argocd`) | Local cluster |
| Phase 6 (optional) | AWS account and credentials; explicit approval before `terraform apply` | You | EKS. Costs roughly US$0.10/h for the EKS control plane plus nodes and NAT gateway: see AWS_INFRASTRUCTURE.md, written with Phase 6. |

GHCR publishing needs no extra credential: the workflow uses the built-in `GITHUB_TOKEN` with
`packages: write`.

## 4. Database schema (summary)

Full DDL, indexes and reasoning: [DATABASE_DESIGN.md](DATABASE_DESIGN.md). Tables are introduced by
the phase that needs them; each phase adds a migration and never rewrites an earlier one.

| Table | Phase | Purpose |
|---|---|---|
| `users` | 1 | One row per person. `github_id` is the stable identity (GitHub logins can be renamed). |
| `github_tokens` | 1 | User-to-server OAuth tokens, **AES-GCM encrypted**, never sent to the browser |
| `sessions` | 1 | SHA-256 hash of the session token, expiry, IP, user agent |
| `workspaces`, `workspace_members` | 1 | Tenancy boundary; role is `owner`, `developer` or `viewer` |
| `projects` | 1 | Repository, Dockerfile path, build context, port, health check path |
| `environments` | 1 | `development`, `staging`, `production` per project: branch, namespace, CPU/memory, replica range, auto-deploy |
| `environment_variables` | 1 | Every value encrypted; secret values are write-only through the API |
| `audit_events` | 1 | Who did what to which resource, written in the same transaction as the change |
| `github_installations`, `webhook_deliveries` | 2 | App installations; delivery IDs for deduplication |
| `deployments`, `deployment_transitions`, `pipeline_stages` | 2 | One row per release attempt; every state change; per-stage CI status |
| `releases` | 4 | Known-good image digests per environment, the rollback targets |
| `vulnerability_reports` | 6 | Trivy summary per image |

## 5. API contracts (summary)

All routes are under `/api/v1`, JSON in and out, errors shaped as
`{"error":{"code":"…","message":"…","request_id":"…"}}`. Full contract: `backend/api/openapi.yaml`
(a test fails if a route exists in the router but not in the spec) and [API_REFERENCE.md](API_REFERENCE.md).

| Area | Routes | Phase |
|---|---|---|
| Auth | `GET /auth/providers`, `GET /auth/github/login`, `GET /auth/github/callback`, `POST /auth/dev-login`, `POST /auth/logout`, `GET /me` | 1 |
| Workspaces | `GET/POST /workspaces`, `GET/PATCH /workspaces/{id}`, members CRUD, `GET /workspaces/{id}/audit-events` | 1 |
| Projects | `GET/POST /workspaces/{id}/projects`, `GET/PATCH/DELETE …/projects/{pid}` | 1 |
| Environments | `GET …/environments`, `PATCH …/environments/{env}`, `GET/PUT/DELETE …/environments/{env}/variables[/{key}]` | 1 |
| GitHub | `GET /github/installations`, `GET /github/installations/{iid}/repositories`, `GET …/branches`, `POST /webhooks/github` | 2 |
| Pipeline | `POST …/projects/{pid}/onboarding` (opens a PR adding the workflow), `POST /pipeline/events` (OIDC-authenticated callback) | 2 |
| Deployments | `POST …/environments/{env}/deployments` (returns `202` + id), `GET …/deployments`, `GET …/deployments/{did}`, `POST …/deployments/{did}/cancel`, `POST …/environments/{env}/rollback` | 2–4 |
| Streams (SSE) | `GET …/deployments/{did}/events`, `GET …/environments/{env}/logs/stream` | 4 |
| Cluster | `GET …/environments/{env}/status` (pods, restarts, events) | 3–4 |
| Metrics | `GET …/environments/{env}/metrics?range=1h` (proxied PromQL) | 5 |

## 6. Deployment state machine

Full diagram and transition table: [DEPLOYMENT_FLOW.md](DEPLOYMENT_FLOW.md). Implemented and tested in
Phase 1 as pure code (`backend/internal/deployments/state.go`) so later phases build on a fixed contract.

```
queued → testing → building → security_scanning → publishing → updating_gitops → syncing → deploying → healthy
   any non-terminal state ──────────────────────────────────────────────────────────────→ failed
   queued … publishing (before Git is touched) ──→ cancelled
   failed ──→ rolled_back   (the failed release was reverted by a rollback deployment)
```

A rollback is a **new** deployment of kind `rollback` that starts at `updating_gitops` (no CI: the
image already passed it). Terminal states are `healthy`, `failed`, `cancelled`, `rolled_back`.
Transitions are applied with a conditional `UPDATE … WHERE status = $expected`, so two workers
processing the same event cannot both move the deployment.

## 7. Security risks and mitigations (summary)

Full threat model: [SECURITY.md](SECURITY.md).

| Risk | Mitigation |
|---|---|
| Running user code on Aether's hosts | Never. CI runs on GitHub runners; Aether only reads results. |
| Forged webhooks or pipeline callbacks | HMAC-SHA256 webhook signatures compared in constant time; OIDC JWT verification for callbacks |
| Duplicate or replayed events | `X-GitHub-Delivery` stored with a unique constraint; idempotency key per (project, environment, commit) |
| Cross-tenant access | Every route under `/workspaces/{id}` checks membership and role; non-members get `404`, not `403`, so IDs can't be probed |
| Token theft | Tokens encrypted at rest (AES-256-GCM), never in API responses, redacted from logs |
| Login CSRF / OAuth code injection | `state` bound to a browser cookie and stored in Redis, plus PKCE (S256) |
| CSRF on API mutations | `SameSite=Lax` cookie plus an Origin check on every unsafe method |
| Secrets in Git | The Helm chart references Secret names only; values never enter the GitOps repository |
| Over-privileged cluster access | Aether's ServiceAccount can read workloads, logs and events in `aether-*` namespaces and manage Secrets there; no cluster-admin |
| Vulnerable images | Trivy gate with a configurable severity threshold; a failed gate is a failed deployment |
| Brute force and abuse | Redis rate limits per IP (auth routes) and per user (API) |

## 8. Phases and order of work

Authentication, authorization, encrypted credential storage and audit logging are part of Phase 1,
not deferred to Phase 6.

1. **Foundation**: monorepo, Go API and worker, PostgreSQL and Redis, GitHub sign-in (plus dev login),
   workspaces and roles, projects and environments, encrypted variables, audit log, Docker Compose,
   Next.js dashboard for all of the above, deployment state machine as tested pure code.
2. **CI pipeline**: GitHub App installation tokens, repository picker, onboarding PR that installs
   the workflow, webhook verification and deduplication, deployment records, Asynq jobs, the real
   GitHub Actions workflow (tests, Gitleaks, build, Trivy, push to GHCR), OIDC callbacks, polling
   fallback.
3. **Continuous delivery**: Kind cluster, Helm chart, Argo CD, GitOps commits through the GitHub
   API, real deployment of `examples/go-api`.
4. **Deployment management**: sync and health tracking, release history, SSE streams, logs, manual
   and automatic rollback with loop protection, per-environment deployment lock.
5. **Observability**: Prometheus, Grafana, Loki, Alertmanager, HPA, k6 load test with measured
   results.
6. **Security and cloud**: Trivy reports in the UI, RBAC hardening, NetworkPolicies, External
   Secrets, Terraform for VPC, EKS and IAM (applied only with approval).
7. **Polish**: frontend refinement, end-to-end tests, benchmarks, complete docs and interview guide.

Each phase ends with: tests run, features verified against real services, progress file updated,
beginner-level explanation, and likely interview questions.
