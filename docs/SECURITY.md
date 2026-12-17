# Security

Basic, explainable controls. Each one lists the test that proves it.

## What is protected

| Asset | Where it lives | Protection |
|---|---|---|
| Session token | Browser cookie `aether_session` | HttpOnly (JavaScript cannot read it), SameSite=Lax, Secure outside development, 7-day sliding expiry. The database stores only its SHA-256 hash. Test: `TestSessionCookieIsHardenedAndStoredHashed` |
| GitHub access/refresh tokens | `github_tokens` table | AES-256-GCM with the user ID as additional data, so a token copied to another user's row does not decrypt. Never sent to the browser. Test: `TestGitHubOAuthFlow` |
| Encryption key | `AETHER_ENCRYPTION_KEY` env var | Never in the database or in Git (`.env` is git-ignored). |
| Projects | `projects` table | Every query includes `owner_id`. Another user's project is 404, so IDs cannot be probed. Test: `TestProjectsArePrivateToTheirOwner` |

## Threats and controls

| Threat | Control | Test |
|---|---|---|
| Stolen database dump reveals sessions | Only token hashes are stored | `TestSessionCookieIsHardenedAndStoredHashed` |
| Login CSRF (attacker finishes their own GitHub login in your browser) | `state` must match the value in this browser's encrypted cookie | `TestGitHubOAuthFlow` |
| Stolen authorization code | PKCE: redeeming the code needs the verifier, which never leaves the server side | `TestGitHubOAuthFlow` (fake GitHub checks the challenge) |
| Tampered or replayed sign-in state | AES-GCM authentication rejects any change; the cookie is cleared after one use; 10-minute expiry inside the encrypted payload | `TestOAuthStateCookieIsEncryptedAndTamperProof`, `TestGitHubOAuthFlow` |
| Open redirect after sign-in (`next=https://evil`) | Only same-site relative paths are allowed | `TestSafeNext` |
| CSRF on API writes | SameSite=Lax cookie, plus POST/PATCH/DELETE rejected when `Origin` is another site or `Sec-Fetch-Site` is cross-site | `TestCrossOriginMutationRejected` |
| Reading or changing someone else's project | `owner_id` in every query, 404 for non-owners | `TestProjectsArePrivateToTheirOwner` |
| Brute force or abuse of sign-in | 30 requests/min per IP on `/auth/*`, 600/min per user elsewhere, `429` + `Retry-After` | `TestRateLimitOnAuthRoutes` |
| Malformed or malicious input | Strict JSON (unknown fields → 400, 1 MiB limit), allow-list regexes, no `..` in paths, DB `CHECK` constraints as a second line | `TestProjectInputValidation`, `validate_test.go` |
| Dev login left on in production | Config refuses `AUTH_DEV_LOGIN=true` unless `AETHER_ENV=development`; the route is not even registered otherwise | config validation |
| Untrusted repository code | Tests and builds run on GitHub's runners, never in Aether. Aether only reads run results. | design; `sync.go` only calls read endpoints |
| Workflow injection through project settings | Values are JSON-quoted into the YAML; the test command must be one line without `${{ }}` | `TestWorkflowQuotesUserValues`, `TestValidTestCommand`, actionlint |
| Failed tests reaching production | `build` job `needs: test`; Aether never moves `failed` forward and only records success when GitHub says `success` | `TestWorkflowStructure`, `TestBuildsBecomeDeployments` (mutation-checked) |
| Over-broad CI permissions | Workflow default `contents: read`; only the build job gets `packages: write` | `TestWorkflowStructure` |
| Token used after it expired | Refreshed under `SELECT … FOR UPDATE` (refresh tokens are single-use); new pair stored encrypted | `TestExpiredTokenIsRefreshed` |
| Container escape / privilege | API image is distroless, runs as non-root (uid 65532), no shell | `backend/Dockerfile` |
| Aether compromised → cluster compromised | Aether's ServiceAccount can only get/list/watch Deployments, ReplicaSets, Pods, pod logs and Events. No writes, no Secrets. Only Argo CD changes the cluster. | `kubectl auth can-i --list` on the live cluster; `TestClient` (only GET requests) |
| Talking to the wrong API server | The Kubernetes client trusts only the cluster's CA certificate; token and CA are files in a git-ignored, `0600` folder | `TestClient` (a server signed by another CA is refused) |
| A values file deploying somewhere it shouldn't | Argo CD AppProject `aether`: source only the GitOps repo, destination only `aether-*` namespaces, only Deployments, Services and Namespaces | `infrastructure/argocd/project.yaml` |
| Project settings injecting YAML into the GitOps repo | Values are JSON-quoted; parsed back with unknown keys rejected | `TestValues` |
| Two writers overwriting each other in Git | Every update names the file's current blob SHA; GitHub answers 409 if it changed | `TestContents`, fake GitHub enforces it |
| App containers with too many privileges | Chart: `runAsNonRoot`, `RuntimeDefault` seccomp, no privilege escalation, read-only root filesystem, all capabilities dropped, no service-account token mounted | live: an image with a named `USER` was refused, and Aether reported why |
| Reading logs of pods outside the project | The pod name must match Kubernetes' name rules and be in the project's own pod list (label selector in the project's namespace); other names → 404 | `TestPodStatusAndLogs` |
| Huge log responses | `tailLines` 10–1000 and `limitBytes` 256 KiB sent to Kubernetes | `TestPodLogs` |
| Rollback to something untested | Only to a deployment that reached `healthy`, i.e. built after passing tests and run successfully before | `TestRollback` |
| Metrics access becoming cluster access | Aether reaches Prometheus through the API server's service proxy. RBAC: verb `get` on `services/proxy`, one `resourceName` (`kps-prometheus:http-web`), one namespace. Other Services, other ports and POST requests are refused | live: 200 for the query; 403 for Grafana's Service, another port name, a POST and Secrets |
| PromQL injection, reading other apps' metrics | Users never send PromQL. Aether builds each query with the project's namespace from its own database; the range is one of four fixed values | `TestMetrics` (every query scoped; another user → 404 with no query sent) |
| Grafana open to anyone | Only reachable through `kubectl port-forward`; anonymous access off; random admin password created once in a cluster Secret, never in Git or `.env`; usage reporting and update checks off | live (anonymous API call → 401) |
| A bad version taking the app down | Rolling update with `maxUnavailable: 0` and readiness probes: old pods keep serving until new ones are ready | live check (failed rollouts left the previous pods untouched) |

## Cloud (S6, Terraform written, not applied)

| Risk | Control | Checked by |
|---|---|---|
| Paid resources created by accident | Nothing in Aether, CI or the Makefile runs `plan` or `apply`; `make tf-check` and CI use a mocked provider with no credentials | `terraform test`; CI job `terraform` has no AWS secrets |
| Kubernetes API open to the internet | `api_allowed_cidrs` is required and `0.0.0.0/0` is rejected | `terraform test` (`api_never_open_to_everyone`) |
| Nodes reachable from the internet | Nodes in private subnets, outbound only through the NAT gateway | `main.tf` review |
| Secrets readable from etcd or disks | KMS envelope encryption of Kubernetes Secrets; encrypted node disks | `main.tf` review |
| Who changed what in the cluster | EKS audit log to CloudWatch (7 days) | `main.tf` review |
| A forgotten cluster running up a bill | AWS budget emails at 50 % / 100 % (actual) and 100 % (forecast); teardown steps in [CLOUD.md](CLOUD.md) | `terraform test` (budget) |
| Credentials or state in Git | `*.tfvars`, `*.tfstate*`, `*.tfplan` and `.terraform/` are git-ignored; Terraform runs in Docker with only the `AWS_*` variables and `~/.aws` (read-only) passed in | `.gitignore`, `scripts/terraform.sh` |

## Rules for later steps (from the plan)

- No secret values in the GitOps repository: it holds image names, ports and sizes only.
- Nothing is created on a paid cloud service without explicit approval.

## Known limits (accepted for this project)

- Rate-limit counters are per process; with several API replicas each counts separately.
- No secret management for application environment variables (out of scope for the simplified version).
- No audit log; the GitOps repo's Git history is the record of what was deployed and when.
- Aether's read-only role is cluster-wide (namespaces are created per project), so it can read
  pods in every namespace, not only `aether-*` ones. It still cannot read Secrets.
- Argo CD itself keeps its default (broad) permissions; the AppProject limits what Aether's apps can do.
- The service-account token is long-lived (a Secret). Delete `aether-reader-token` to revoke it.
