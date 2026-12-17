# API Reference

The machine-readable contract is [`backend/api/openapi.yaml`](../backend/api/openapi.yaml), also
served by the API at `GET /api/v1/openapi.yaml`. `TestOpenAPIMatchesRouter` fails the build if a
route exists in the router but not in the spec, or the other way round.

## Conventions

| Topic | Rule |
|---|---|
| Base path | `/api/v1`. Browsers call it through the dashboard origin (`http://localhost:3000/api/v1/...`). |
| Auth | `aether_session` cookie from sign-in. No bearer tokens in Phase 1. |
| Bodies | `Content-Type: application/json` required on writes (415 otherwise); max 1 MiB; unknown fields → 400. |
| Errors | `{"error":{"code":"validation_failed","message":"…","fields":{"port":"must be between 1 and 65535"},"request_id":"…"}}` |
| Status codes | 400 malformed · 401 not signed in · 403 role lacks permission · 404 not found **or not a member** · 409 conflict (duplicate, last owner, personal-workspace rules) · 415 not JSON · 422 validation · 429 rate limited (with `Retry-After`) · 500 internal (with request ID) |
| IDs | UUIDs. Environments are addressed by name: `development`, `staging`, `production`. |
| Pagination | Keyset: `?limit=&before=<id>`, response carries `next_before`. |
| Headers | Every response has `X-Request-Id`. |

## Endpoints (Phase 1)

| Method | Path | Min role | Notes |
|---|---|---|---|
| GET | `/auth/providers` | public | `{github, dev_login}` |
| GET | `/auth/github/login?next=` | public | 302 to GitHub |
| GET | `/auth/github/callback` | public | 302 to `next` or `/login?error=` |
| POST | `/auth/dev-login` | public, dev only | `{login}` |
| POST | `/auth/logout` | signed in | 204 |
| GET | `/me` | signed in | |
| GET / POST | `/workspaces` | signed in | POST creates a team workspace |
| GET / PATCH / DELETE | `/workspaces/{id}` | viewer / owner / owner | personal workspaces cannot be deleted |
| GET / POST | `/workspaces/{id}/members` | viewer / owner | add by login of an existing user |
| PATCH / DELETE | `/workspaces/{id}/members/{userId}` | owner | last owner protected |
| GET | `/workspaces/{id}/audit-events` | owner | newest first |
| GET / POST | `/workspaces/{id}/projects` | viewer / developer | POST also creates 3 environments |
| GET / PATCH / DELETE | `/workspaces/{id}/projects/{pid}` | viewer / developer / owner | slug and repository immutable |
| GET | `…/projects/{pid}/environments` | viewer | |
| PATCH | `…/environments/{env}` | developer | partial update |
| GET | `…/environments/{env}/variables` | viewer | secret values are `null` |
| PUT / DELETE | `…/environments/{env}/variables/{key}` | developer | PUT returns 201 on create, 200 on replace |
| GET | `/healthz`, `/readyz` (outside `/api/v1`) | public | liveness; readiness checks PostgreSQL and Redis |

## Example

```bash
# Sign in locally (dev login) and keep the cookie
curl -c jar -X POST localhost:3000/api/v1/auth/dev-login \
  -H 'Content-Type: application/json' -d '{"login":"alice"}'

WS=$(curl -s -b jar localhost:3000/api/v1/workspaces | jq -r '.workspaces[0].id')

curl -b jar -X POST localhost:3000/api/v1/workspaces/$WS/projects \
  -H 'Content-Type: application/json' \
  -d '{"name":"Hello API","repo_full_name":"octo/hello-api","port":8080}'
```

Planned routes for later phases are listed in [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md#5-api-contracts-summary).
