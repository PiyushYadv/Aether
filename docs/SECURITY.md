# Security

Implemented controls are marked ✅ (with the test that proves them where one exists).
Planned controls are marked 🔜 with their phase.

## Trust boundaries

```mermaid
flowchart LR
    subgraph Untrusted
        U[Browser / any HTTP client]
        RC[User repository code<br/>Dockerfiles, tests]
        WH[Inbound webhooks and callbacks]
    end
    subgraph Platform["Aether trust zone"]
        API[API + worker]
        PG[(PostgreSQL)]
        RD[(Redis)]
        KEY[[AETHER_ENCRYPTION_KEY]]
    end
    subgraph Delegated["Third-party, scoped"]
        GH[GitHub: OAuth, App, Actions runners]
        K8S[Kubernetes cluster]
    end
    U -->|session cookie, Origin-checked| API
    WH -->|HMAC / OIDC verified 🔜| API
    RC -->|runs ONLY on GitHub runners| GH
    API --> PG & RD
    KEY -.-> API
    API -->|least-privilege ServiceAccount 🔜| K8S
```

| Boundary | What crosses it | Control |
|---|---|---|
| Browser → API | Every request | Session cookie (HttpOnly, SameSite=Lax, Secure on HTTPS), Origin check, strict JSON, size limit, validation, authorization, rate limits ✅ |
| User code → anything | Dockerfiles, tests, build scripts | Never executed by Aether. Runs on GitHub's ephemeral runners 🔜 Phase 2 |
| GitHub → API | Webhooks, CI callbacks | HMAC-SHA256 signature (webhooks), GitHub OIDC JWT (callbacks), delivery-ID dedup 🔜 Phase 2 |
| API → Kubernetes | Read workloads, logs, events; write Secrets in app namespaces | Namespaced Role, no cluster-admin, no write access to Deployments 🔜 Phase 3 |
| API → Git | Image digests in values files | GitHub App installation token scoped to the GitOps repository 🔜 Phase 3 |

## Threats and controls

| Threat | Control | Status / proof |
|---|---|---|
| Reading another tenant's data | Workspace membership checked by one SQL query before any handler; projects looked up with `workspace_id` in the WHERE clause; non-members get 404 | ✅ `TestWorkspaceIsolation` |
| Privilege escalation within a workspace | One permission table (`workspaces/authz.go`); every mutating handler calls `Require(permission)` | ✅ `TestRolePolicy`, `TestRoleEnforcement` |
| Locking everyone out of a workspace | Last-owner protection with `SELECT … FOR UPDATE` on owner rows | ✅ `TestRoleEnforcement` |
| Session theft via XSS | Cookie is HttpOnly; API sets CSP `default-src 'none'` on JSON | ✅ `TestSessionCookieIsHardenedAndStoredHashed`, browser check: `document.cookie` has no session |
| Session theft via database leak | Only SHA-256 of the token is stored | ✅ `TestSessionCookieIsHardenedAndStoredHashed` |
| Stale access after logout / removal | Server-side sessions deleted on logout; membership re-checked on every request | ✅ `TestLogoutRevokesSession`, removal case in `TestRoleEnforcement` |
| CSRF | SameSite=Lax + Origin/Sec-Fetch-Site check on unsafe methods + JSON-only bodies | ✅ `TestCrossOriginMutationRejected` |
| Login CSRF, OAuth code interception | `state` bound to browser cookie and Redis (single-use GETDEL); PKCE S256 | ✅ `TestGitHubOAuthFlow` |
| Open redirect after login | `next` must be a same-site relative path | ✅ `TestSafeNext` |
| GitHub token theft | AES-256-GCM at rest, never returned by the API, redacted from logs | ✅ `TestGitHubOAuthFlow`, `TestRedactsSensitiveKeysAndTokens` |
| Secret variable disclosure | Encrypted at rest; write-only API (value always `null`); never in audit metadata | ✅ `TestSecretVariablesAreWriteOnlyAndEncrypted` |
| Ciphertext swapping in the database | AAD binds ciphertext to `environment_id:key` / `user_id` | ✅ `TestWrongAADFails`, swap case in `TestSecretVariablesAreWriteOnlyAndEncrypted` |
| Path traversal into the CI workflow | Dockerfile path / build context must be relative, no `..` | ✅ `TestValidRelPath` |
| Brute force / abuse | 30 req/min per IP on auth routes; 600 req/min per user on the API | ✅ `TestRateLimitOnAuthRoutes` |
| Dev login reachable in production | Config refuses to start with `AUTH_DEV_LOGIN=true` unless `AETHER_ENV=development`; route not registered otherwise | ✅ `config.Load` |
| Leaking internals in errors | Non-API errors become a generic 500 with a request ID; details only in server logs | ✅ `httpx.WriteError` |
| Forged webhooks / replays | HMAC verification, delivery-ID uniqueness | 🔜 Phase 2 |
| Malicious images | Trivy gate with severity threshold; Gitleaks secret scanning | 🔜 Phase 2/6 |
| Cluster blast radius | Namespaced RBAC, pod security contexts (non-root, read-only root FS, drop ALL capabilities), NetworkPolicies | 🔜 Phase 3/6 |

## Encryption key management

`AETHER_ENCRYPTION_KEY` (32 random bytes) encrypts GitHub tokens and variable values.

- Generated locally by `make env` with `openssl rand -base64 32`; never committed (`.env` is git-ignored).
- Ciphertexts carry a key-version byte. Rotation plan: add a second key with version 2, encrypt new
  writes with it, re-encrypt old rows in a background job, then retire version 1.
- Losing the key makes stored tokens and variables unreadable (users sign in again and re-enter
  variables). This is deliberate: there is no recovery path an attacker could use either.
- In production the key belongs in a secret manager (AWS Secrets Manager via External Secrets, Phase 6).

## Known limitations (stated honestly)

- **Development login** bypasses GitHub. It exists so the platform can be run without creating a
  GitHub App and is guarded as described above.
- **Kubernetes Secrets** (Phase 3) are only base64-encoded in etcd unless etcd encryption is
  enabled. Kind does not enable it. Documented for the local setup; EKS encrypts with KMS.
- **Rate limiting is fixed-window**, which can admit up to 2× the limit across a window edge.
- **Members must sign in once** before they can be added; there are no email invitations yet.
