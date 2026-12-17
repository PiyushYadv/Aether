# Aether

A self-service deployment platform. Connect a GitHub repository; Aether builds, tests, scans and
deploys it to Kubernetes through GitOps, and lets you roll back with one click.

> **Status: Phase 1 of 7 complete** (foundation: auth, tenancy, projects, environments, encrypted
> secrets, audit log, dashboard). Deployments start in Phase 2. See
> [docs/IMPLEMENTATION_PROGRESS.md](docs/IMPLEMENTATION_PROGRESS.md) for exactly what is done and
> how each piece was verified.

## How it works (target design)

```mermaid
flowchart LR
    A[git push] --> B[GitHub Actions<br/>tests · Gitleaks · build · Trivy]
    B -->|image digest| C[Aether]
    C -->|commit| D[(GitOps repo)]
    D --> E[Argo CD]
    E --> F[Kubernetes]
    C -.->|read-only status, logs, metrics| F
```

Aether never runs user code (CI runs on GitHub's runners) and never writes Deployments to the
cluster directly (Argo CD does). Details: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Stack

Go 1.26 (chi, pgx, sqlc, Asynq, slog) · PostgreSQL 17 · Redis 7.4 · Next.js 16, TypeScript,
Tailwind 4, shadcn/ui, TanStack Query · Docker Compose. Later phases: Kind, Helm, Argo CD,
Prometheus, Grafana, Loki, Terraform/EKS.

## Run it locally

Requirements: Docker, Go 1.25+, Node 22+ with pnpm, `openssl`.

```bash
make env          # creates .env with a fresh encryption key
make up           # PostgreSQL + Redis
make migrate      # apply database migrations
```

Then, in three terminals:

```bash
make api
```

```bash
make worker
```

```bash
cd apps/web && pnpm install && pnpm dev
```

Open http://localhost:3000 and use **Development login** (any name). It is enabled by
`AUTH_DEV_LOGIN=true` and refused unless `AETHER_ENV=development`.

Or run everything in containers:

```bash
make up-all
```

### GitHub sign-in (optional in Phase 1)

1. GitHub → Settings → Developer settings → **GitHub Apps** → New GitHub App.
2. Callback URL: `http://localhost:3000/api/v1/auth/github/callback`. Webhook: uncheck "Active"
   for now (Phase 2 configures it).
3. Put the App's **Client ID** and a generated **client secret** into `.env` as
   `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET`, restart the API.

## Tests

```bash
make test-backend   # Go unit + integration tests (needs `make up`)
```

```bash
make test-web       # Vitest component tests
```

Integration tests run the real HTTP stack against real PostgreSQL and Redis: tenant isolation,
role enforcement, OAuth state/PKCE, CSRF, rate limits, write-only secrets, audit trail, and
OpenAPI/router drift.

## Repository layout

```
apps/web/              Next.js dashboard
backend/
  cmd/{api,worker,migrate}
  internal/            auth, github, workspaces, projects, deployments (state machine),
                       audit, jobs, database (+ sqlc output), platform/{crypto,httpx,logging,ratelimit}
  migrations/          SQL migrations (embedded)
  api/openapi.yaml     API contract
  tests/               integration tests
docs/                  architecture, security, API, database, interview guide, progress
infrastructure/        Kubernetes, Helm, Argo CD, Terraform (from Phase 3)
examples/              sample apps (Phase 2)
```

## Documentation

| | |
|---|---|
| [Implementation plan](docs/IMPLEMENTATION_PLAN.md) | Decisions, credentials, schema, API and phases |
| [Architecture](docs/ARCHITECTURE.md) | Components, modules, request and auth flows, failure behaviour |
| [Deployment flow](docs/DEPLOYMENT_FLOW.md) | End-to-end sequence and state machine |
| [Database design](docs/DATABASE_DESIGN.md) | ER diagram, constraints, indexes |
| [API reference](docs/API_REFERENCE.md) | Conventions and endpoints |
| [Security](docs/SECURITY.md) | Trust boundaries, threats, controls and the tests proving them |
| [Trade-offs](docs/TRADE_OFFS.md) | What was chosen and when the alternative wins |
| [Interview guide](docs/INTERVIEW_GUIDE.md) | Concepts, choices and likely questions |
| [Progress](docs/IMPLEMENTATION_PROGRESS.md) | What is done and how it was verified |

CI/CD, Kubernetes, GitOps, AWS, benchmarks and troubleshooting docs are written in the phases that
build those parts.
