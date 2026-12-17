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

## Endpoints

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
| POST | `/projects` | Create. Required: `name`, `repo_full_name`, `port`. Defaults: branch `main`, test command `go test ./...`, Dockerfile `Dockerfile`, context `.`, health `/healthz`, 1 replica, 250 millicores, 256 MiB. `slug` is derived from the name if omitted. |
| GET | `/projects/{id}` | |
| PATCH | `/projects/{id}` | Send only what changes. `slug` and `repo_full_name` cannot change (422). |
| DELETE | `/projects/{id}` | 204. Also removes the app from the GitOps repo; if GitHub refuses, 502 and the project is kept. |
| GET | `/projects/{id}/workflow` | `{path, content, image_repository}`: the workflow YAML to commit |
| GET | `/projects/{id}/deployments` | `{deployments, last_synced_at, sync_error, deploys_enabled, namespace}`, 50 newest first. Each deployment includes `gitops_commit_sha`, `gitops_commit_url` and `deploy_started_at` once it was deployed. |
| POST | `/projects/{id}/deployments/sync` | Check GitHub now; same response. Fixable problems come back in `sync_error`, not as an HTTP error. 10/min per user. |
| GET | `/projects/{id}/deployments/{deploymentID}` | One deployment |
| POST | `/projects/{id}/deployments/{deploymentID}/rollback` | 201 with the new `rollback` deployment. 409 (rollout running, already running, deploying off), 422 (never healthy), 502 (GitHub refused the commit). 10/min per user. |
| GET | `/projects/{id}/status` | `{cluster: connected\|not_configured\|unreachable, message, namespace, deployment, pods}`, read live from Kubernetes |
| GET | `/projects/{id}/pods/{pod}/logs?tail=200&previous=false` | `{pod, previous, tail, logs, fetched_at}`; only pods of this project's app |
| GET | `/projects/{id}/metrics?range=15m\|1h\|6h\|24h` | `{prometheus: connected\|not_configured\|unreachable, message, range, step_seconds, start, end, cpu_millicores, memory_mib, restarts, cpu_request_millicores, memory_limit_mib}`. Points are `{t, v}` (Unix seconds); missing steps are missing, not 0. About 120 points, step ≥ 15 s. |

Example:

```bash
curl -s -c jar -H 'Content-Type: application/json' -d '{"login":"alice"}' localhost:8080/api/v1/auth/dev-login
curl -s -b jar -H 'Content-Type: application/json' -d '{"name":"Hello Go","repo_full_name":"octo/hello-go","port":8080}' localhost:8080/api/v1/projects
```
