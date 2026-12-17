# Architecture

Status legend: ✅ implemented and verified · 🔜 designed, arrives in a later phase (see
[IMPLEMENTATION_PROGRESS.md](IMPLEMENTATION_PROGRESS.md)).

## Overall architecture

```mermaid
flowchart LR
    subgraph Browser
        UI[Next.js dashboard]
    end
    subgraph Aether["Aether (Docker Compose locally)"]
        WEB[Next.js server<br/>/api/* rewrite ✅]
        API[Go API<br/>chi, modular monolith ✅]
        WK[Go worker<br/>Asynq ✅]
        PG[(PostgreSQL<br/>source of truth ✅)]
        RD[(Redis<br/>jobs, rate limits,<br/>OAuth state ✅)]
    end
    subgraph GitHub
        GHAPP[GitHub App<br/>OAuth ✅ · webhooks 🔜]
        GHA[Actions runners<br/>tests, Gitleaks, build, Trivy 🔜]
        GHCR[(GHCR images 🔜)]
        GITOPS[(GitOps repo 🔜)]
    end
    subgraph Cluster["Kubernetes (Kind / EKS)"]
        ARGO[Argo CD 🔜]
        APPS[User workloads 🔜]
        PROM[Prometheus · Loki · Grafana 🔜]
    end

    UI -->|same-origin, cookie| WEB --> API
    API --> PG
    API --> RD
    WK --> PG
    WK --> RD
    API <-->|OAuth code + PKCE| GHAPP
    GHAPP -.->|webhooks| API
    GHA -.->|OIDC-signed callbacks| API
    GHA -.-> GHCR
    WK -.->|commit image digest| GITOPS
    ARGO -.->|pull| GITOPS
    ARGO -.->|apply| APPS
    API -.->|client-go, read-only| APPS
    API -.->|PromQL| PROM
```

## Processes

| Process | Binary | Responsibility | Scales by |
|---|---|---|---|
| API | `backend/cmd/api` | HTTP API, auth, authorization, validation, webhooks (Phase 2), SSE (Phase 4) | Stateless: run N replicas behind a load balancer. Sessions live in PostgreSQL, rate-limit counters in Redis. |
| Worker | `backend/cmd/worker` | Asynq jobs and periodic schedules. Phase 1: expired-session cleanup. Later: GitOps commits, health watching, rollbacks. | Run N replicas; Asynq hands each task to one worker; `asynq.Unique` stops duplicate scheduled tasks. |
| Migrate | `backend/cmd/migrate` | Applies SQL migrations under a PostgreSQL advisory lock | Run once per deploy (or `MIGRATE_ON_START=true`). |
| Web | `apps/web` | Next.js dashboard; proxies `/api/*` to the API | Stateless. |

## Backend modules

The backend is a **modular monolith**: one Go module, packages with explicit dependencies.
`internal/server` is the only package that knows every module; it wires them together.

```mermaid
flowchart TD
    server --> auth & workspaces & projects
    projects --> workspaces
    workspaces --> auth
    auth -->|Provisioner interface| workspaces
    auth --> github
    auth & workspaces & projects --> audit
    auth & workspaces & projects --> database
    projects --> crypto
    auth --> crypto
    server --> ratelimit & httpx
    jobs --> database
    deployments["deployments<br/>(state machine, pure)"]
```

| Package | Role |
|---|---|
| `internal/config` | Reads and validates environment variables once, at startup. Refuses dev login outside development. |
| `internal/platform/httpx` | Error envelope, strict JSON decoding, request IDs, client IP, access log, panic recovery, security headers |
| `internal/platform/crypto` | AES-256-GCM with key version byte and row-binding associated data |
| `internal/platform/logging` | `slog` setup with redaction of sensitive keys and token-shaped strings |
| `internal/platform/ratelimit` | Redis fixed-window limiter, fails open |
| `internal/database` | Pool, migrations (goose, embedded), transactions; `db/` is sqlc output |
| `internal/auth` | GitHub OAuth (state + PKCE), dev login, server-side sessions, Origin check |
| `internal/github` | GitHub HTTP client behind an `OAuth` interface (fake in tests) |
| `internal/workspaces` | Tenancy, roles and the permission table, membership middleware, members, audit log API |
| `internal/projects` | Projects, environments, encrypted variables, input validation, namespace naming |
| `internal/audit` | Writes audit rows inside the caller's transaction |
| `internal/deployments` | Deployment state machine (pure logic, fully tested); persistence arrives in Phase 2 |
| `internal/jobs` | Asynq task types, handlers, schedules |

The prompt's suggested folders `pipeline`, `gitops`, `kubernetes`, `monitoring` and `events` are
created when their phase adds real code, rather than as empty packages.

### Request path

```mermaid
sequenceDiagram
    participant B as Browser
    participant N as Next.js
    participant M as Middleware chain
    participant H as Handler
    participant P as PostgreSQL
    B->>N: PATCH /api/v1/workspaces/{ws}/projects/{p}/environments/production
    N->>M: proxy (adds X-Forwarded-For)
    Note over M: RequestContext → AccessLog → Recover → SecurityHeaders<br/>→ CheckOrigin → RequireUser (session lookup)<br/>→ rate limit (per user) → workspace membership (404 if none)<br/>→ project scoped to workspace (404 if not in it)
    M->>H: ctx has user, workspace+role, project
    H->>H: Require(project:write) → 403 if role lacks it
    H->>H: decode strictly, validate fields → 422 with field errors
    H->>P: BEGIN; UPDATE environments …; INSERT audit_events …; COMMIT
    H-->>B: 200 JSON
```

## Authentication flow

```mermaid
sequenceDiagram
    autonumber
    participant B as Browser
    participant A as Aether API
    participant R as Redis
    participant G as GitHub
    participant P as PostgreSQL
    B->>A: GET /auth/github/login?next=/w/…
    A->>R: SET oauth:state:<state> {pkce_verifier, next} EX 600
    A-->>B: 302 to GitHub + Set-Cookie aether_oauth_state=<state>
    B->>G: authorize (state, code_challenge=S256(verifier))
    G-->>B: 302 /auth/github/callback?code&state
    B->>A: callback (+ state cookie)
    A->>A: cookie state == query state (constant time)
    A->>R: GETDEL oauth:state:<state> (single use)
    A->>G: POST access_token (code, client_secret, code_verifier)
    G-->>A: user-to-server token (+ refresh token)
    A->>G: GET /user
    A->>P: BEGIN: upsert user by github_id, personal workspace if new,<br/>encrypt+store tokens, create session (sha256), audit; COMMIT
    A-->>B: 302 next + Set-Cookie aether_session (HttpOnly, SameSite=Lax)
```

## Failure behaviour (Phase 1)

| Failure | Behaviour |
|---|---|
| PostgreSQL down at startup | API and worker retry the connection for 30 s, then exit non-zero (container restarts). |
| PostgreSQL down at runtime | Requests return 500 with a request ID; `/readyz` returns 503 so a load balancer stops routing. |
| Redis down | Rate limiting fails open (logged). OAuth login fails with a clear error; existing sessions keep working (they are in PostgreSQL). `/readyz` reports it. |
| Worker crashes mid-task | Asynq re-queues the task after its lease expires; handlers are idempotent. |
| Two processes run migrations | The PostgreSQL advisory lock serialises them; the second finds nothing to do (tested). |
| API process receives SIGTERM | Stops accepting connections, drains in-flight requests for up to 20 s. |
