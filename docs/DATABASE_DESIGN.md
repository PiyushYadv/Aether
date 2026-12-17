# Database Design

PostgreSQL 17 is the source of truth for users, tenancy, project configuration and (from Phase 2)
deployment history. Migrations live in `backend/migrations/` and are applied by goose. Queries are
plain SQL in `backend/internal/database/queries/`; sqlc generates the Go code in
`backend/internal/database/db/`.

## Relationships (Phase 1)

```mermaid
erDiagram
    users ||--o| github_tokens : "has (encrypted)"
    users ||--o{ sessions : "signs in with"
    users ||--o{ workspace_members : "belongs via"
    workspaces ||--o{ workspace_members : "has"
    workspaces ||--o{ projects : "owns"
    projects ||--|{ environments : "development / staging / production"
    environments ||--o{ environment_variables : "configures (encrypted)"
    workspaces ||--o{ audit_events : "records"
    users ||--o{ audit_events : "acts in"

    users { uuid id PK; bigint github_id UK; citext login UK; text name; citext email; text avatar_url }
    github_tokens { uuid user_id PK; bytea access_token_enc; bytea refresh_token_enc; timestamptz access_expires_at }
    sessions { uuid id PK; bytea token_hash UK; uuid user_id FK; timestamptz expires_at }
    workspaces { uuid id PK; citext slug UK; text name; bool is_personal }
    workspace_members { uuid workspace_id PK; uuid user_id PK; workspace_role role }
    projects { uuid id PK; uuid workspace_id FK; citext slug; text repo_full_name; text default_branch; text dockerfile_path; text build_context; int port; text health_check_path }
    environments { uuid id PK; uuid project_id FK; environment_name name; text branch; text namespace UK; int cpu_request_millicores; int memory_limit_mib; int min_replicas; int max_replicas; bool auto_deploy }
    environment_variables { uuid id PK; uuid environment_id FK; text key; bytea value_enc; bool is_secret }
    audit_events { bigint id PK; uuid workspace_id FK; uuid actor_user_id FK; text action; text target_type; text target_id; jsonb metadata }
```

## Design notes

| Choice | Reason |
|---|---|
| UUID primary keys (`gen_random_uuid()`) | IDs appear in URLs; sequential integers would leak counts and invite enumeration. |
| `citext` for login, email and slugs | Case-insensitive uniqueness (`Alice` and `alice` are the same login) without `lower()` everywhere. |
| `users.github_id` is the identity, not `login` | GitHub users can rename. On sign-in we upsert by `github_id`; if another stale row holds the new login, it is renamed first, in the same transaction. Dev-login users have `github_id IS NULL` and a `dev:` login prefix, which GitHub logins can never contain. |
| Tokens stored as `bytea` ciphertext | AES-256-GCM with a random nonce. The first byte of the ciphertext is a key version, so the key can be rotated (see SECURITY.md). |
| Sessions store `sha256(token)`, not the token | A database leak does not yield usable session cookies. |
| `workspace_role` and `environment_name` are PostgreSQL enums | The database rejects invalid values even if application validation has a bug. |
| CHECK constraints on resources (`request <= limit`, `0 <= min <= max <= 20`, port range, variable key format) | Defence in depth: invalid configuration cannot be stored, whatever the code path. |
| `environments.namespace` is unique and derived once at creation | The Kubernetes namespace (`ae-<slug>-<6 hex>-<dev|stg|prod>`, at most 63 characters) never changes, even if the project is renamed, so Git paths and cluster objects stay stable. |
| `audit_events.workspace_id ON DELETE SET NULL` | Deleting a workspace must not erase the record of who deleted it. |
| Audit rows written in the same transaction as the change | An action is never recorded without happening, or done without being recorded. |

## Indexes

| Index | Serves |
|---|---|
| `sessions(token_hash)` unique | Session lookup on every request |
| `sessions(expires_at)` | The worker's expired-session cleanup |
| `workspace_members(user_id)` | "Which workspaces can I see?" |
| `projects(workspace_id, slug)` unique | Project list and slug uniqueness per workspace |
| `environments(project_id, name)` unique | One environment of each kind per project |
| `environment_variables(environment_id, key)` unique | Upsert by key |
| `audit_events(workspace_id, created_at DESC)` | Audit log page, newest first |

## Planned tables (later phases)

| Table | Phase | Key columns |
|---|---|---|
| `github_installations` | 2 | `installation_id`, `account_login`, `workspace_id` |
| `webhook_deliveries` | 2 | `delivery_id` UNIQUE, `event`, `received_at`: deduplication |
| `deployments` | 2 | `environment_id`, `kind` (`push`/`manual`/`rollback`), `status`, `commit_sha`, `commit_message`, `image_ref`, `image_digest`, `idempotency_key` UNIQUE, `initiated_by`, `error`, timestamps |
| `deployment_transitions` | 2 | `deployment_id`, `from_status`, `to_status`, `at`, `detail` |
| `pipeline_stages` | 2 | `deployment_id`, `name`, `status`, `started_at`, `finished_at`, `log_url` |
| `releases` | 4 | `environment_id`, `deployment_id`, `image_digest`, `became_healthy_at`: rollback targets |
| `vulnerability_reports` | 6 | `deployment_id`, counts per severity, `policy_passed` |
