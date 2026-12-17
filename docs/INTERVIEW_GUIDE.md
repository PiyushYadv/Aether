# Interview Guide

Written phase by phase. Each section explains what was built from the fundamentals, why, how it
works in this codebase, the alternatives, and questions an interviewer is likely to ask, with
answers you can defend by pointing at code and tests.

---

## Phase 1: Foundation

### The 60-second pitch

> "Aether is an internal developer platform. A developer connects a GitHub repo and gets CI,
> image scanning, GitOps-based deployment to Kubernetes and rollback, without writing manifests.
> Phase 1 is the secure foundation: GitHub sign-in, multi-tenant workspaces with role-based
> access, project and environment configuration with encrypted secrets, and an audit trail.
> It's a Go modular monolith with an async worker, PostgreSQL as the source of truth, Redis for
> jobs and rate limits, and a Next.js dashboard. Tenant isolation, CSRF, OAuth PKCE and secret
> handling are all covered by integration tests against real Postgres and Redis."

### Concepts in plain language

**Modular monolith.** One program, split into packages that only talk through small interfaces.
You get the simplicity of one deployable (one database transaction can cover "change the project
and write the audit row") without the tangle of a big-ball-of-mud. *In Aether:* `internal/server`
wires `auth`, `workspaces`, `projects`. `auth` needs to create a personal workspace but can't
import `workspaces` (that would be a cycle), so it depends on a tiny `Provisioner` interface that
`workspaces` implements. That is dependency inversion in one line.

**Sessions vs JWTs.** A session is a random string the server remembers; a JWT is a signed
statement the server doesn't need to remember. JWTs can't be revoked before they expire without
adding a denylist (which is a session table again). *In Aether:* a 256-bit random token in an
HttpOnly cookie; the database stores only `sha256(token)`, so a DB leak doesn't leak sessions.

**OAuth 2.0 authorization code flow + PKCE.** The browser goes to GitHub, the user approves,
GitHub sends the browser back with a one-time `code`, and the server swaps that code (plus its
client secret) for a token. Two attacks matter:
- *Login CSRF*: an attacker makes your browser finish *their* login. Defence: `state`, random,
  stored in Redis *and* in a cookie on your browser; the callback must present both.
- *Code interception*: someone steals the code. Defence: PKCE. The server sends GitHub
  `sha256(verifier)` up front and the raw `verifier` only when redeeming, so a stolen code alone
  is useless.

**CSRF.** A malicious site makes your browser send a request to Aether with your cookie. Three
layers: `SameSite=Lax` (cookie not sent on cross-site POST), an Origin check on every unsafe
method, and requiring `application/json` (an HTML form can't send that cross-site without a CORS
preflight, which we never approve).

**RBAC and tenant isolation.** Authentication is *who you are*; authorization is *what you may
do*. Aether has a single permission table (`workspaces/authz.go`). Isolation is enforced twice:
membership middleware (one SQL join), and every project lookup includes `workspace_id` in the
WHERE clause. Non-members get **404**, so you can't tell whether an ID exists.

**Authenticated encryption (AES-GCM).** Encrypts *and* detects tampering. A random 12-byte nonce
per value means encrypting the same secret twice gives different ciphertexts. *Associated data*
(AAD) is authenticated but not encrypted: Aether uses `env_var:<environment_id>:<key>`, so if
someone with DB access copies a ciphertext to another row, decryption fails (there's a test that
does exactly this).

**At-least-once delivery and idempotency.** Job queues can deliver a task twice (worker crashes
after doing the work, before acknowledging). So handlers must be safe to run twice. The session
cleanup is naturally idempotent; the deployment state machine treats a repeated transition as a
no-op.

**State machines.** A deployment's status may only move along defined edges. Encoding them in one
function (`deployments.Validate`) plus a conditional SQL update (`WHERE status = $expected`)
means late, duplicated or out-of-order events can't move a deployment backwards or skip the
security scan.

### Technology choices

| Technology | What it is | Why here | Alternatives |
|---|---|---|---|
| Go + chi | Compiled language with cheap concurrency; chi is a small router compatible with `net/http` | Fast, single static binary (38 MB distroless image), strong stdlib; chi adds route groups and middleware without a framework | Gin/Echo (own context types), Java/Spring (heavier), Node (single-threaded CPU) |
| PostgreSQL | Relational DB with transactions, constraints, enums, JSONB | Tenancy and history need joins, foreign keys and transactions; CHECK constraints are a second validation layer | MySQL (fine), MongoDB (weak cross-document guarantees) |
| pgx + sqlc | Native Postgres driver; codegen from SQL | Type-safe queries without an ORM | GORM, ent, sqlx |
| Redis + Asynq | In-memory store; job queue library on top | Short-lived state (OAuth state with TTL, rate-limit counters) and jobs with retries | RabbitMQ, SQS, River (Postgres-backed queue) |
| slog | Go's structured logger | Standard library; `ReplaceAttr` hook gives central redaction | zap, zerolog |
| Next.js + TanStack Query | React framework; server-state cache | Routing, build, proxy; Query gives caching, retries and invalidation | Vite SPA + React Router |
| Docker Compose | Multi-container local runtime | Reproducible local stack in one command | Tilt, Skaffold (later with Kind) |

### Likely questions

1. **Why not microservices?** Nothing here needs independent scaling or separate teams yet.
   Microservices would replace in-process calls with network calls and turn "change + audit row"
   into a distributed transaction. The module boundaries are already explicit, so a module can be
   extracted later if a real reason appears.
2. **How do you stop user A seeing user B's project?** Show `workspaces.Middleware` (one join
   proves membership), `GetProject` (`WHERE id=$1 AND workspace_id=$2`), and
   `TestWorkspaceIsolation`, which also tries putting B's project ID under A's own workspace URL.
3. **Why 404 instead of 403 for non-members?** 403 confirms the resource exists. 404 reveals
   nothing. Members who lack a permission get 403 because they already know it exists.
4. **What happens if two owners demote each other at the same moment?** Each transaction does
   `SELECT … FOR UPDATE` on the owner rows before counting. The second waits for the first to
   commit, then sees one owner left and is refused with 409.
5. **Where is the GitHub token, and who can read it?** Encrypted with AES-256-GCM in
   `github_tokens`, bound to the user ID via AAD. It's never in an API response; the logger
   redacts token-shaped strings even if someone logs one by mistake.
6. **How would you rotate the encryption key?** Ciphertexts start with a version byte. Add key v2,
   write new values with it, background-re-encrypt v1 rows, then remove v1.
7. **Why server-side sessions if every request hits the database?** It's one indexed lookup by a
   unique hash (sub-millisecond). It buys instant revocation. If it ever became hot, cache it in
   Redis with a short TTL.
8. **How do you make sure the API docs don't lie?** `TestOpenAPIMatchesRouter` walks the chi
   router and the OpenAPI file and fails on any difference.
9. **What does the worker do if Redis restarts?** Asynq reconnects. Tasks are persisted in Redis
   (AOF enabled in Compose). Anything lost is re-creatable: scheduled tasks re-enqueue, and from
   Phase 2 a reconciliation poller re-derives pending work from PostgreSQL.
10. **What's the difference between readiness and liveness?** Liveness (`/healthz`): the process
    is alive; restart it if not. Readiness (`/readyz`): it can serve traffic now (DB and Redis
    reachable); stop routing to it if not, but don't restart.
11. **Why does the rate limiter fail open?** Rate limiting is abuse protection, not
    authorization. Failing closed would turn a Redis blip into a full outage. Authorization never
    depends on Redis.
12. **Why are secret variables write-only even for owners?** A stolen owner session should not be
    able to read production credentials. The app needs the value at deploy time, people don't.

### Things to be honest about

- GitHub sign-in is covered by tests with a fake GitHub but has not yet been run against
  github.com (needs your GitHub App).
- The dev login exists for local development and cannot be enabled in production mode.
- Deployment pages don't exist yet because there's no deployment data; that is Phase 2+.
