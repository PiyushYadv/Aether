# Trade-offs

Each entry: what was chosen, what it costs, and when the other option would win.

| Decision | Chosen | Alternative | Why chosen | When the alternative wins |
|---|---|---|---|---|
| Service shape | Modular monolith + worker | Microservices | One deploy, one DB transaction for "change + audit", no network hops between modules | Separate teams owning modules, or modules with very different scaling needs |
| Sessions | Opaque token, hash in PostgreSQL | Stateless JWT | Instant revocation; no token readable by JS; one indexed lookup per request is cheap | Many independent services verifying identity without a shared DB |
| Data access | sqlc + pgx | GORM / ent | SQL is reviewable, types are generated, no reflection or hidden queries | Very dynamic queries (complex filters) where a builder saves code |
| Migrations | goose, embedded, advisory lock | golang-migrate, Atlas | Embeds in the binary; provider API without globals; built-in Postgres session lock | Declarative schema diffing (Atlas) for large teams |
| Jobs | Asynq on Redis | Kafka, Temporal, River (Postgres) | Retries, backoff, uniqueness, schedules, small API | Temporal for long multi-step workflows with human waits; River to avoid Redis entirely |
| Rate limit | Fixed window in Redis | Token bucket / GCRA | Two commands, easy to explain and test | When bursts at window edges matter |
| Rate limiter on Redis failure | Fail open | Fail closed | A Redis blip should not take the API down | Endpoints where abuse is costlier than downtime (e.g. paid actions) |
| Tenant check failures | 404 | 403 | Doesn't reveal that a workspace/project ID exists | Internal tools where clarity beats secrecy |
| Secrets at rest | App-level AES-GCM | pgcrypto, KMS envelope encryption | Key never reaches the DB; AAD binds rows; portable | Cloud deployments: KMS envelope encryption with per-tenant data keys |
| Secret variables | Write-only | Reveal to owners | A compromised owner session cannot exfiltrate secrets | Teams that need to recover lost values (keep them in a vault instead) |
| Frontend data | Client components + TanStack Query over the Go API | Server Components fetching on the server | Go API stays the single source of truth and authorization point; one auth model | SEO-heavy or first-paint-critical pages |
| API access from browser | Same-origin rewrite | CORS with credentials | No CORS config; cookie is first-party | API consumed by third-party origins |
| Members | Must have signed in once | Email invitations | No email infrastructure needed in Phase 1 | Real teams onboarding people who have never visited |
| Personal workspace | Single member | Allow sharing | Keeps "personal" meaning something; teams use team workspaces | — |
