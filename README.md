# Aether

A small self-service deployment platform. Push code to GitHub; GitHub Actions tests it and builds a
Docker image; Aether writes the new image tag to a GitOps repository; Argo CD deploys it to
Kubernetes; Prometheus and Grafana watch it. The Aether dashboard shows deployment history, health,
logs and metrics, and rolls back with one click.

> **Status: all 7 steps done** (2026-12-17). Everything runs free on a laptop with Kind and was
> checked live end to end with a real GitHub repository. Terraform for an optional AWS EKS setup is
> written and tested offline, **not applied** ([cost and steps](docs/CLOUD.md)). What is done and
> how each part was verified: [docs/IMPLEMENTATION_PROGRESS.md](docs/IMPLEMENTATION_PROGRESS.md).
>
> This is the simplified version of a larger design, which is saved in
> [docs/archive/](docs/archive/README.md) and on the `full-version` branch.

![Aether project page: pods, resource charts and deployment history](docs/screenshots/project.png)

## What it does

- **CI:** generates a GitHub Actions workflow (test → build → push `ghcr.io/<repo>:<sha>`, amd64 +
  arm64). A failed test never produces an image.
- **CD with GitOps:** after a successful build, Aether commits the image tag to the GitOps repo;
  Argo CD applies a shared Helm chart. Aether watches the rollout and marks it healthy, or failed
  with Kubernetes' reason ("can't pull the image… is the package public?").
- **Operate:** live pod status, real pod logs (including before the last restart), and rollback to
  any earlier healthy version: a Git commit, no rebuild, no `kubectl`.
- **Monitor:** CPU, memory and restart charts from Prometheus, and a Grafana dashboard.
- **Safe by default:** GitHub tokens encrypted at rest, hashed sessions, ownership checks on every
  project, read-only cluster access, one rollout per project at a time.

| Deployment history with real failures | Rollback is a Git commit |
|---|---|
| ![Deployments](docs/screenshots/deployments.png) | ![Rollback confirmation](docs/screenshots/rollback.png) |
| **Resource use from Prometheus** | **Grafana dashboard** |
| ![Metrics](docs/screenshots/metrics.png) | ![Grafana](docs/screenshots/grafana.png) |

## How it works

```mermaid
flowchart LR
    Dev[git push] --> GHA[GitHub Actions<br/>test · build · push]
    GHA -->|image :sha| GHCR[(GHCR)]
    A[Aether] -->|polls runs| GHA
    A -->|commits image tag| G[(GitOps repo)]
    G --> Argo[Argo CD] --> K[Kubernetes]
    A -.->|read-only: pods, logs| K
    P[Prometheus] --> K
    A -.->|PromQL| P
```

Aether never runs your code (GitHub Actions does) and never changes the cluster itself (Argo CD
does). Details: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) ·
[deployment flow](docs/DEPLOYMENT_FLOW.md).

## Measured, not estimated

From the live checks on 2026-12-17 (Kind on an Apple Silicon Mac, `PiyushYadv/hello-go`):

| What | Result |
|---|---|
| Push → healthy (`5eff5c6`) | 2 m 45 s: build ~110 s (tests + two-platform image), 12 s until Aether's next poll, rollout 43 s |
| Rollback from the dashboard | healthy after 51 s; the app answered with the old version |
| Broken test pushed | failed after 24 s; no image built, nothing deployed |
| 17,400 requests in 90 s | CPU peaked at 177m (Prometheus' own max: 176.7m), memory 15–16 MiB |
| Monitoring cost in the cluster | Prometheus up to 393 MiB, Grafana ~255 MiB |
| Tests | 35 Go integration tests (real PostgreSQL) + 9 unit-test packages, 36 frontend tests, 3 Terraform tests |

The table in [IMPLEMENTATION_PROGRESS.md](docs/IMPLEMENTATION_PROGRESS.md) links each number to
the check that produced it. A 2-minute walkthrough: [docs/DEMO.md](docs/DEMO.md).

## Stack

Go 1.26 (chi, pgx, sqlc, slog) · PostgreSQL 17 · Next.js 16, TypeScript, Tailwind 4, shadcn/ui,
TanStack Query · Docker Compose · GitHub Actions · Kind, Helm, Argo CD · Prometheus, Grafana ·
Terraform (AWS EKS, optional).

## Run it locally

Requirements: Docker, Go 1.26+, Node 22+ with pnpm, `openssl`.

```bash
make env          # creates .env with a fresh encryption key
make up           # PostgreSQL
```

Then, in two terminals:

```bash
make api          # applies migrations if MIGRATE_ON_START=true, or run `make migrate` first
```

```bash
cd apps/web && pnpm install && pnpm dev
```

Open http://localhost:3000 and use **Sign in without GitHub** (any name). It is enabled by
`AUTH_DEV_LOGIN=true` and refused unless `AETHER_ENV=development`.

Or run everything in containers (postgres, api, web):

```bash
make up-all
```

### GitHub sign-in (needed to read builds)

1. GitHub → Settings → Developer settings → **GitHub Apps** → New GitHub App.
2. Callback URL: `http://localhost:3000/api/v1/auth/github/callback`. Webhook: uncheck "Active"
   (Aether polls GitHub instead of receiving webhooks).
3. Repository permissions: **Actions: Read-only**, **Contents: Read and write** (Aether commits to
   the GitOps repo), Metadata: Read-only. Install the App on your app repository **and** the
   GitOps repository.
4. Put the App's **Client ID** and a generated **client secret** into `.env` as
   `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET`, and restart the API.

### Deploying to a local Kubernetes cluster (free)

Needs `kind`, `kubectl` and `helm` (`brew install kind kubectl helm`), and about 2 GB of Docker
memory.

1. Create an empty **public** GitHub repository for the GitOps state (it holds no secrets) and add
   `GITOPS_REPO=<owner>/<name>` to `.env`.
2. `make gitops-init`: copies the Helm chart into it.
3. `make cluster-up`: creates the Kind cluster `aether`, installs Argo CD, points it at the GitOps
   repo and writes Aether's read-only cluster credentials to `.aether/k8s/` (git-ignored).
4. Restart the API (`make up-all`). The log says `deploys enabled`.
5. Make the image package public on GitHub (Packages → package → settings), so Kind can pull it.

Every successful build is now deployed. `make argocd-ui` opens Argo CD on
http://localhost:8081; `make app-forward NS=<namespace>` opens an app on http://localhost:8082.
`make cluster-down` deletes the cluster.

### Metrics (optional)

`make monitoring-up` installs Prometheus and Grafana into the cluster (needs about 1 GB more
memory for Docker). The project page then shows CPU, memory and restart charts. `make grafana-ui`
opens Grafana on http://localhost:3001 with the "Aether apps" dashboard; the password is random
and printed by that command.

## Tests

```bash
make test-backend   # Go unit + integration tests (needs `make up`)
```

```bash
make test-web       # Vitest component tests
```

```bash
make tf-check       # Terraform fmt, validate, tflint and a mocked plan (no AWS account)
```

Integration tests run the real HTTP stack against real PostgreSQL: sign-in (OAuth state, PKCE,
encrypted state cookie), sessions, project ownership (another user's project is a 404), input
validation, CSRF, rate limits, OpenAPI/router drift, builds becoming deployments (fake GitHub API),
rollouts, rollback rules, pod logs and metrics scoping (fake cluster and Prometheus).

## Try the build pipeline

See [examples/hello-go](examples/hello-go/README.md): push the example app to a repository of
your own, commit the workflow Aether generates, and watch builds appear. This needs GitHub sign-in
(above), because Aether reads workflow runs with your GitHub token.

## Repository layout

```
apps/web/              Next.js dashboard
backend/
  cmd/{api,migrate}    the API server (one binary) and a migration CLI
  internal/            auth, github, projects, deployments (status rules, sync, deploy, rollout,
                       rollback, pods, metrics), kube, metrics, database (+ sqlc output),
                       platform/{crypto,httpx,logging,ratelimit}, server (routing)
  migrations/          SQL migrations (embedded in the binary)
  api/openapi.yaml     API contract
  tests/               integration tests
examples/hello-go/      demo app: Go service, tests, Dockerfile
infrastructure/        Kind config, Argo CD setup, the app Helm chart, Aether's read-only RBAC,
                       monitoring (Prometheus/Grafana values, dashboard), terraform/aws (optional EKS)
scripts/               cluster-up, gitops-init, monitoring-up, terraform (Docker wrapper)
docs/                  plan, architecture, security, API, database, interview guide, progress
```

## Documentation

| | |
|---|---|
| [Implementation plan](docs/IMPLEMENTATION_PLAN.md) | Scope, decisions, steps S1–S7 |
| [Architecture](docs/ARCHITECTURE.md) | Components, code layout, request and sign-in flows |
| [Deployment flow](docs/DEPLOYMENT_FLOW.md) | Push-to-running sequence and deployment statuses |
| [Database design](docs/DATABASE_DESIGN.md) | Tables, constraints, indexes |
| [API reference](docs/API_REFERENCE.md) | Conventions and endpoints |
| [Security](docs/SECURITY.md) | Threats, controls and the tests proving them |
| [Cloud (optional)](docs/CLOUD.md) | Terraform for AWS EKS, cost estimate, apply and tear down |
| [Trade-offs](docs/TRADE_OFFS.md) | What was chosen and when the alternative wins |
| [Demo script](docs/DEMO.md) | A 2-minute walkthrough, and what to show live |
| [Interview guide](docs/INTERVIEW_GUIDE.md) | How to explain each part, and likely questions |
| [Progress](docs/IMPLEMENTATION_PROGRESS.md) | What is done and how it was verified |
