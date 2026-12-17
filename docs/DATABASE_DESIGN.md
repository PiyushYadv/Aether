# Database Design

PostgreSQL 17. Schema: [`backend/migrations/00001_init.sql`](../backend/migrations/00001_init.sql).
Queries are plain SQL in `internal/database/queries/`; [sqlc](https://sqlc.dev) generates typed Go
functions from them, so there is no ORM and every query is visible.

```mermaid
erDiagram
    users ||--o{ sessions : "signs in with"
    users ||--o| github_tokens : "has"
    users ||--o{ projects : "owns"
    projects ||--o{ deployments : "S2: has"
```

| Table | Purpose | Key constraints |
|---|---|---|
| `users` | People who can sign in | `github_id` unique (NULL only for dev-login users); `login` unique, case-insensitive (`citext`) |
| `github_tokens` | The user's GitHub tokens, AES-GCM encrypted (`bytea`) | One row per user (`user_id` primary key) |
| `sessions` | Server-side sessions | `token_hash` unique (SHA-256 of the cookie); indexes on `user_id` and `expires_at` for lookups and cleanup |
| `projects` | One application each | `UNIQUE (owner_id, slug)`; `namespace` globally unique and ≤ 63 chars; `CHECK`s on slug format, port, replicas (1–5), CPU (50–2000 m), memory (64–4096 MiB) |
| `deployments` | S2: one row per build/rollout | S2: `UNIQUE (project_id, workflow_run_id)` so polling the same GitHub run twice cannot create two deployments |

Design notes:

- **Validation twice.** Go validates input to give friendly per-field messages; `CHECK`
  constraints make invalid rows impossible even if a bug skips validation.
- **Ownership in SQL.** Project queries take `owner_id`, so forgetting an authorization check in a
  handler is not possible: the query itself cannot return another user's row.
- **`ON DELETE CASCADE`** from users to sessions, tokens and projects: deleting a user leaves nothing behind.
- **Migrations** run under a PostgreSQL advisory lock, so two API replicas starting at once do
  not both migrate.
