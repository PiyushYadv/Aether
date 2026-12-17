# Database Design

PostgreSQL 17. Schema: [`00001_init.sql`](../backend/migrations/00001_init.sql) (users, sessions,
tokens, projects), [`00002_deployments.sql`](../backend/migrations/00002_deployments.sql) and
[`00003_rollouts.sql`](../backend/migrations/00003_rollouts.sql) (GitOps commit, rollout start, one
rollout per project) and [`00004_rollbacks.sql`](../backend/migrations/00004_rollbacks.sql)
(`rollback_of`).
Queries are plain SQL in `internal/database/queries/`; [sqlc](https://sqlc.dev) generates typed Go
functions from them, so there is no ORM and every query is visible.

```mermaid
erDiagram
    users ||--o{ sessions : "signs in with"
    users ||--o| github_tokens : "has"
    users ||--o{ projects : "owns"
    projects ||--o{ deployments : "has"
```

| Table | Purpose | Key constraints |
|---|---|---|
| `users` | People who can sign in | `github_id` unique (NULL only for dev-login users); `login` unique, case-insensitive (`citext`) |
| `github_tokens` | The user's GitHub tokens, AES-GCM encrypted (`bytea`) | One row per user (`user_id` primary key) |
| `sessions` | Server-side sessions | `token_hash` unique (SHA-256 of the cookie); indexes on `user_id` and `expires_at` for lookups and cleanup |
| `projects` | One application each, plus the result of the last GitHub check (`last_synced_at`, `sync_error`) | `UNIQUE (owner_id, slug)`; `namespace` globally unique and ≤ 63 chars; `CHECK`s on slug format, port, replicas (1–5), CPU (50–2000 m), memory (64–4096 MiB), test command length |
| `deployments` | One row per attempt to run one commit | `UNIQUE (project_id, workflow_run_id, run_attempt)`: polling the same run cannot create two rows; `CHECK`s on `kind`, `status` and the SHA format; partial index on `status = 'building'` for the "unfinished builds" lookup; **partial unique index on `(project_id) WHERE status = 'deploying'`**: at most one rollout per project, enforced by the database; `gitops_commit_sha` (SHA format `CHECK`) and `deploy_started_at` record the deploy; `rollback_of` points at the deployment a rollback restores (`CHECK`: rollbacks have no workflow run) |

Design notes:

- **Validation twice.** Go validates input to give friendly per-field messages; `CHECK`
  constraints make invalid rows impossible even if a bug skips validation.
- **Ownership in SQL.** Project queries take `owner_id`, so forgetting an authorization check in a
  handler is not possible: the query itself cannot return another user's row.
- **`ON DELETE CASCADE`** from users to sessions, tokens and projects: deleting a user leaves nothing behind.
- **Migrations** run under a PostgreSQL advisory lock, so two API replicas starting at once do
  not both migrate.

## Locks

Starting a rollout (the poller's deploy, a rollback) takes a transaction-scoped advisory lock,
`pg_advisory_xact_lock(hashtextextended('deploy:' || project_id, 0))`. It is released when the
transaction ends, so a crash can't leave it held. Different projects don't block each other.
