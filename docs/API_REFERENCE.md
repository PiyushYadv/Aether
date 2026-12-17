# API Reference

The machine-readable contract is [`backend/api/openapi.yaml`](../backend/api/openapi.yaml), served at
`/api/v1/openapi.yaml`. A test fails if a route is added without documenting it.

## Conventions

- Base path `/api/v1`, JSON in and out. Auth is the `aether_session` cookie.
- Unknown JSON fields are rejected (400). Bodies over 1 MiB are rejected.
- Errors always look like:

  ```json
  { "error": { "code": "validation_failed", "message": "…", "fields": { "port": "must be between 1 and 65535" }, "request_id": "…" } }
  ```

| Status | Meaning |
|---|---|
| 400 | Malformed JSON or unknown field |
| 401 | Not signed in, or session expired |
| 403 | Cross-site write rejected |
| 404 | Does not exist **or is not yours** (deliberately the same answer) |
| 422 | Validation failed; `fields` says which |
| 429 | Rate limited; see `Retry-After` |

## Endpoints (step S1)

| Method | Path | Notes |
|---|---|---|
| GET | `/healthz`, `/readyz` | Outside `/api/v1`. Liveness, and readiness (checks PostgreSQL). |
| GET | `/auth/providers` | `{github, dev_login}`: which sign-in buttons to show |
| GET | `/auth/github/login?next=` | Redirects to GitHub |
| GET | `/auth/github/callback` | Redirects to `next`, or `/login?error=<code>` |
| POST | `/auth/dev-login` | `{login}`; development only |
| POST | `/auth/logout` | 204 |
| GET | `/me` | Signed-in user |
| GET | `/projects` | `{projects: [...]}`, newest first |
| POST | `/projects` | Create. Required: `name`, `repo_full_name`, `port`. Defaults: branch `main`, Dockerfile `Dockerfile`, context `.`, health `/healthz`, 1 replica, 250 millicores, 256 MiB. `slug` is derived from the name if omitted. |
| GET | `/projects/{id}` | |
| PATCH | `/projects/{id}` | Send only what changes. `slug` and `repo_full_name` cannot change (422). |
| DELETE | `/projects/{id}` | 204 |

Routes for later steps (deployments, rollback, status, logs, metrics) are listed in
[IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md#6-api-all-under-apiv1-json-session-cookie).

Example:

```bash
curl -s -c jar -H 'Content-Type: application/json' -d '{"login":"alice"}' localhost:8080/api/v1/auth/dev-login
curl -s -b jar -H 'Content-Type: application/json' -d '{"name":"Hello Go","repo_full_name":"octo/hello-go","port":8080}' localhost:8080/api/v1/projects
```
