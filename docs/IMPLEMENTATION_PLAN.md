# Aether: Implementation Plan (simplified version)

> **Scope change (2026-12-17).** Aether is now built as a **simplified** platform that a fresher can
> explain end to end in a DevOps interview. The full design (multi-tenant workspaces, GitHub App
> webhooks, OIDC callbacks, Asynq, a 12-state deployment state machine, DevSecOps, EKS) is saved for
> later: see [archive/README.md](archive/README.md) and the `full-version` git branch.

## 1. What Aether is

A self-service deployment platform. A developer pushes code to GitHub; GitHub Actions tests it and
builds a Docker image; Aether records the build, updates a GitOps repository; Argo CD deploys it to
Kubernetes; Prometheus and Grafana monitor it. The Aether dashboard shows deployment history,
application health, logs and metrics, and can roll back to an earlier version with one click.

**Interview pitch (30 seconds):** "When I push code, GitHub Actions tests it and builds a Docker
image tagged with the commit SHA. Aether notices the successful build, writes that image tag into a
GitOps repository, and Argo CD syncs the change into a Kubernetes cluster. Aether then watches the
rollout until the pods are healthy, keeps the deployment history, shows pod logs and Prometheus
metrics, and rolls back by writing an older image tag to Git."

## 2. Architecture

```mermaid
flowchart LR
    Dev[Developer] -->|git push| GH[(App repository<br/>on GitHub)]
    GH --> GHA[GitHub Actions<br/>test · build · push]
    GHA -->|image :sha| GHCR[(GitHub Container<br/>Registry)]
    A[Aether<br/>Go API + Next.js] -->|poll workflow runs| GHA
    A -->|commit image tag| GO[(GitOps repository)]
    GO --> ARGO[Argo CD]
    ARGO -->|apply| K8S[Kubernetes<br/>Kind locally]
    GHCR -.->|pull image| K8S
    A -->|read pods, logs<br/>read-only| K8S
    PROM[Prometheus] -->|scrape| K8S
    A -->|PromQL| PROM
    GRAF[Grafana] --> PROM
```

Six moving parts, each with one job:

| Component | Job | Why it is here |
|---|---|---|
| GitHub Actions | Run tests, build the image, push it | CI belongs on CI runners; Aether never runs user code |
| GHCR | Store images, tagged by commit SHA | Free with GitHub, one tag per commit makes rollbacks exact |
| GitOps repo | Desired state: which image each app runs | Git history doubles as deployment history and audit trail |
| Argo CD | Make the cluster match Git | Standard GitOps tool; Aether never `kubectl apply`s |
| Kubernetes (Kind) | Run containers, restart them, check health | Free local cluster; same API as EKS |
| Prometheus + Grafana | Metrics and dashboards | Industry standard, installed with one Helm chart |
| **Aether** | Glue + dashboard: projects, deployment history, rollback, logs, metrics | The part you wrote and can explain line by line |

## 3. Decisions (and what changed from the full version)

| # | Decision | Full version did | Why simpler is fine here |
|---|---|---|---|
| D1 | **One Go binary** (API + a background poller goroutine) and PostgreSQL. No worker process, no Redis, no Asynq | API + Asynq worker + Redis | One process is easier to run and explain. The poller is a `time.Ticker` loop. |
| D2 | **Aether polls the GitHub Actions API** for finished runs (every 20 s) | Signed webhooks + OIDC callbacks + polling fallback | Works on a laptop with no tunnel and no inbound traffic. Polling is easy to reason about. |
| D3 | **Image tag = commit SHA** (`ghcr.io/<owner>/<repo>:<sha>`) | Digest reported by CI | Deterministic: Aether knows the image name from the run alone. |
| D4 | **Aether is the only writer of the GitOps repo** (deploy and rollback use the same code path) | Same | One place changes what runs; rollback is "commit an older tag". |
| D5 | **Single owner per project**, GitHub sign-in | Workspaces, members, owner/developer/viewer roles | Authorization stays simple: you see only your own projects (404 otherwise). |
| D6 | **One environment per project** (a namespace `aether-<slug>-<id prefix>`) | development/staging/production | Removes a whole dimension from the UI, API and GitOps layout. |
| D7 | **Five deployment statuses**: `building → built → deploying → healthy`, or `failed`; rollbacks are deployments of kind `rollback` | 12 statuses, cancellation, transition table | Still prevents invalid moves (a small `canTransition` function) but fits on one slide. |
| D8 | **No secret management**: plain, non-secret environment variables only (or none in step S1) | AES-GCM encrypted write-only secrets | "Complex secrets management" is out of scope. Real secrets never go into the GitOps repo. |
| D9 | **Read-only Kubernetes access** for Aether (pods, logs, events, Argo CD Applications) | Same, plus Secrets | Aether never writes to the cluster; only Argo CD does. |
| D10 | **Terraform + AWS are optional** and applied only with your explicit approval | Phase 6 | Everything core runs free on a laptop. |
| D11 | **One rollout per project at a time**; a newer build waits, older ones are never deployed over newer ones | Deployment queue in the worker | Easy to reason about; enforced by a partial unique index |
| D12 | **Images built for amd64 and arm64** | amd64 only | Kind on Apple Silicon is arm64; found in the live check |

Kept from the full version because they are basic and cheap: GitHub sign-in with `state` + PKCE,
server-side sessions (hashed tokens, HttpOnly cookie), the user's GitHub token encrypted at rest,
Origin/CSRF check, strict JSON input validation, structured logs, health/readiness endpoints, a CI
workflow for this repo, Docker Compose.

## 4. Deployment flow

```mermaid
sequenceDiagram
    autonumber
    actor Dev
    participant GH as GitHub
    participant CI as GitHub Actions
    participant A as Aether
    participant G as GitOps repo
    participant Argo as Argo CD
    participant K as Kubernetes
    Dev->>GH: git push main
    GH->>CI: run aether.yml
    CI->>CI: tests → docker build → push :sha
    loop every 20 s
        A->>GH: list workflow runs for main
    end
    A->>A: new run → deployment "building"; success → "built", then "deploying"
    Note over A: failed run → deployment "failed" (tests or build failed), nothing deployed
    A->>G: commit apps/<project>/values.yaml image.tag = sha
    Argo->>G: detect change
    Argo->>K: rolling update
    A->>K: watch rollout (ready replicas, restarts)
    A->>A: "healthy", or "failed" after timeout
```

**Rollback:** pick an earlier healthy deployment → Aether commits its tag → a new deployment of
kind `rollback` starts at `deploying` (its image was built before) and follows the same path.

**Rules that stay non-negotiable:** a failed test or build never deploys (the workflow only pushes
an image if tests pass, and Aether only deploys successful runs); no secret values in Git; Aether
has no write access to the cluster.

## 5. Data model

```mermaid
erDiagram
    users ||--o{ sessions : has
    users ||--o| github_tokens : has
    users ||--o{ projects : owns
    projects ||--o{ deployments : has
    users { uuid id; bigint github_id; text login }
    github_tokens { uuid user_id; bytea access_token_enc; bytea refresh_token_enc }
    sessions { uuid id; bytea token_hash; timestamptz expires_at }
    projects { uuid id; uuid owner_id; text name; text slug; text repo_full_name; text branch; text dockerfile_path; text build_context; int port; text health_check_path; int replicas; int cpu_millicores; int memory_mib; text namespace }
    deployments { uuid id; uuid project_id; text kind; text status; text commit_sha; text commit_message; text image; bigint workflow_run_id; int run_attempt; text error; timestamptz started_at; timestamptz built_at; timestamptz finished_at }
```

`deployments` has a unique `(project_id, workflow_run_id, run_attempt)` so polling the same run
twice never creates two deployments, and a "Re-run" on GitHub is a new deployment.

## 6. API (all under `/api/v1`, JSON, session cookie)

| Method | Path | Purpose |
|---|---|---|
| GET | `/auth/providers`, `/auth/github/login`, `/auth/github/callback`; POST `/auth/dev-login`, `/auth/logout`; GET `/me` | Sign-in (kept from Phase 1) |
| GET / POST | `/projects` | List / create your projects |
| GET / PATCH / DELETE | `/projects/{id}` | Project settings |
| GET | `/projects/{id}/workflow` | The GitHub Actions workflow to add to the repo |
| GET | `/projects/{id}/deployments` | Deployment history |
| POST | `/projects/{id}/deployments/sync` | Check GitHub now ("Check now" button) |
| GET | `/projects/{id}/deployments/{did}` | One deployment |
| POST | `/projects/{id}/deployments/{did}/rollback` | Roll back to this deployment's image |
| GET | `/projects/{id}/status` | Pods, ready replicas, restarts, Argo CD sync/health |
| GET | `/projects/{id}/logs?pod=&tail=` | Recent pod logs |
| GET | `/projects/{id}/metrics?range=1h` | CPU, memory, restarts from Prometheus |
| GET | `/healthz`, `/readyz` | Liveness / readiness |

## 7. Credentials and manual setup (requested only when a step needs them)

| Step | What | Used for |
|---|---|---|
| S2 | **GitHub App** client ID + secret (sign-in), permissions: Actions **read**, Contents **read & write**, Metadata read; installed on your app repo **and** the GitOps repo | Aether reads workflow runs and commits image tags using your signed-in token |
| S2 | A test **app repository** (Aether provides `examples/hello-go`) | The demo |
| S3 | A **GitOps repository** (public: no secrets in it, and Argo CD needs no credentials); the GitHub App installed on it | Desired state for Argo CD |
| S3 | `brew install kind kubectl helm` (the `argocd` CLI is not needed) | Local cluster |
| S3 | Make the GHCR package public (or add an image pull secret) | Kind pulling the image |
| S6 (optional) | AWS account; explicit approval before any `terraform apply` | EKS |

Nothing is provisioned on a paid service without your explicit go-ahead.

## 8. Steps

Each step ends with tests run, the feature verified for real, the progress file updated, and a
beginner explanation plus likely interview questions in the interview guide.

| Step | What gets built | You will be able to explain |
|---|---|---|
| **S1. Simplify the foundation** | Refactor Phase 1 to the model above: remove workspaces/members/roles, environments, encrypted variables, audit log, Asynq worker and Redis (OAuth state moves to a cookie, rate limiting in memory). Projects belong to a user. Dashboard updated to match. | Go API structure, sessions vs JWTs, OAuth + PKCE, why one binary |
| **S2. CI** | `examples/hello-go` (Go app + tests + Dockerfile); the workflow template (test → build → push `:sha`); the GitHub poller that records builds as deployments; deployment history page | Docker images and layers, GitHub Actions jobs/steps, container registries |
| **S3. CD with GitOps** | Kind cluster script, Argo CD install, a generic Helm chart in the GitOps repo, Aether commits image tags, rollout watching → `healthy`/`failed` | Kubernetes Deployments, Services, probes, rolling updates, GitOps, Argo CD sync |
| **S4. Operate** | Pod status and logs in the dashboard, manual rollback, basic health checks (readiness/liveness probes) | Kubernetes RBAC, logs, why rollback = Git revert |
| **S5. Monitor** | kube-prometheus-stack via Helm, CPU/memory/restart charts in the dashboard, a Grafana dashboard | Prometheus scraping, PromQL basics, Grafana |
| **S6. Cloud (optional)** | Terraform for a small EKS setup, applied only with approval, with a cost estimate first | Terraform state/plan/apply, EKS basics |
| **S7. Polish** | README, architecture diagram, demo script, interview guide, measured (never invented) numbers | The whole story in 2 minutes |

## 9. Interview preparation map

| Topic (≈ prep time) | Where it lives in Aether |
|---|---|
| DevOps and CI/CD fundamentals (1 h) | §4 flow, `docs/DEPLOYMENT_FLOW.md` |
| Docker (1.5 h) | `examples/hello-go/Dockerfile`, `backend/Dockerfile` (multi-stage, distroless) |
| GitHub Actions (1 h) | the workflow template, `.github/workflows/ci.yml` |
| Kubernetes (2.5 h) | the Helm chart, Kind setup, Aether's read-only RBAC |
| Argo CD and GitOps (1 h) | GitOps repo layout, the commit Aether makes |
| Prometheus and Grafana (1 h) | Helm values, PromQL queries in the metrics endpoint |
| Terraform and AWS (1.5 h, optional) | `infrastructure/terraform` (S6) |
| Project walkthrough (2 h) | `docs/INTERVIEW_GUIDE.md` |
