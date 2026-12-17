# Interview Guide

How to explain Aether, step by step. Each section grows as a step is built. Answer in your own
words; the bullets are what a good answer contains.

## The 30-second pitch

"Aether is a small deployment platform I built. When I push code, GitHub Actions runs the tests
and builds a Docker image tagged with the commit SHA. Aether sees the successful build, writes that
tag into a GitOps repository, and Argo CD deploys it to Kubernetes. Aether watches the rollout,
keeps deployment history, shows logs and Prometheus metrics, and rolls back by writing an older tag
to Git. The backend is Go with PostgreSQL, the dashboard is Next.js."

Be honest about status: today sign-in, projects and the CI half (builds tracked as deployments)
are done (S1–S2); say which later steps are finished at the time of the interview.

## S1: the foundation

### What to explain

**Request flow.** Browser → Next.js (proxies `/api/v1`) → Go API middleware chain (request ID,
logging, panic recovery, security headers, CSRF origin check, session check, rate limit) →
handler → PostgreSQL. Walk through `PATCH /projects/{id}` using [ARCHITECTURE.md](ARCHITECTURE.md).

**Sessions vs JWT.** A random 32-byte token goes into an HttpOnly cookie; the DB stores only its
SHA-256 hash. Logout deletes the row, so it takes effect at once, which a JWT cannot do without a
blocklist. JavaScript cannot read the cookie, so an XSS bug cannot steal it.

**OAuth with GitHub.** Redirect to GitHub with `state` and a PKCE challenge; GitHub redirects back
with a `code`; the server exchanges `code` + verifier for a token. `state` stops login CSRF, PKCE
makes a stolen code useless. The state lives in an AES-GCM encrypted cookie, so no Redis is needed.

**Authorization.** Every project query includes `owner_id = <you>`. Someone else's project returns
404 rather than 403, so attackers cannot even confirm an ID exists. The test
`TestProjectsArePrivateToTheirOwner` proves it, and fails if you remove the condition (I checked).

**Encryption at rest.** The GitHub token is encrypted with AES-256-GCM. GCM also authenticates: a
changed byte makes decryption fail. The user ID is "additional data", so a ciphertext copied to
another row will not decrypt.

**Why one binary.** Fewer moving parts. Background work is a goroutine with a ticker; graceful
shutdown waits for in-flight requests when Kubernetes sends SIGTERM.

**Health checks.** `/healthz` = "the process is alive" (liveness: restart if failing).
`/readyz` = "I can serve traffic, the DB answers" (readiness: stop routing traffic if failing).

**Testing.** Unit tests for pure logic (validation, state rules, rate limiter); integration tests
that start the real router against a real PostgreSQL; a test that fails if the OpenAPI document and
the router disagree. A browser walkthrough found a real bug (the edit form sent read-only fields)
that unit tests had missed; there is now a test for it.

### Likely questions

| Question | Points to make |
|---|---|
| Why not store the session token itself? | A DB leak would let anyone log in as anyone. A hash is useless to an attacker, like a password hash. |
| What does SameSite=Lax do? | The browser does not send the cookie on cross-site POSTs, which blocks most CSRF. The Origin check covers the rest. |
| How would you scale the API to 3 replicas? | It is stateless apart from PostgreSQL. The only per-process thing is the rate-limit counter; move it to Redis if that matters. Migrations use an advisory lock so replicas don't race. |
| Why PostgreSQL CHECK constraints if Go validates? | Defence in depth: a bug or a manual SQL change still cannot create an invalid project. |
| What happens if the DB goes down? | `/readyz` fails so traffic stops; requests return 500 with a request ID; nothing is half-written because multi-step writes use transactions. |
| Why 404 instead of 403? | 403 confirms the resource exists. 404 reveals nothing. |
| What is a goroutine? | A lightweight thread managed by the Go runtime; thousands are cheap. The cleanup loop is one. |

## S2: CI with GitHub Actions

### What to explain

**Docker image vs container.** An image is a read-only template (layers of files plus a start
command); a container is a running instance of it. `examples/hello-go/Dockerfile` is
**multi-stage**: stage 1 has the Go compiler (~300 MB) and builds the binary; stage 2 copies only
the binary onto a distroless base, so the final image is ~14 MB, has no shell, and runs as non-root.

**Layers and caching.** Each Dockerfile instruction is a layer. `COPY go.mod` then
`go mod download` comes before `COPY . .`, so changing code does not re-download dependencies. In
CI, `cache-from/cache-to: type=gha` stores layers in GitHub's cache between runs.

**The workflow.** Two **jobs** on fresh Ubuntu runners: `test` runs the test command; `build`
has `needs: test`, so it only starts if tests passed. That one line is the rule "a failed test
never ships". **Steps** inside a job run in order; `uses:` runs a published action (checkout,
Docker login, build-push), `run:` runs a shell command.

**Registry and tags.** Images go to GitHub Container Registry, `ghcr.io/<owner>/<repo>:<commit
SHA>`. One tag per commit means "what code is running" and "roll back to X" are exact. The job
logs in with the built-in `GITHUB_TOKEN`; `permissions: packages: write` is given to the build job
only (least privilege).

**Polling vs webhooks.** Aether asks GitHub every 20 s for recent runs of `aether.yml`.
Webhooks would be instant but need a public URL and signature checks; polling works on a laptop
and is easy to reason about. Cost: ~180 API calls/hour per project, well under GitHub's 5000/hour.

**Making polling safe to repeat.** Unique key `(project, run id, attempt)` with `ON CONFLICT DO
NOTHING`, and status changes as compare-and-set (`UPDATE … WHERE status = 'building'`). Running the
poll twice, or on two servers, gives the same result.

**Failures are explained.** When a run fails, Aether asks GitHub which job failed and stores
"Tests failed, so no image was built" or "image build failed". If Aether can't read GitHub at all
(not signed in with GitHub, workflow missing), the dashboard says that instead of showing nothing.

### Likely questions

| Question | Points to make |
|---|---|
| Why build in GitHub Actions and not in Aether? | Building runs arbitrary code from the repository (Dockerfile, tests). On GitHub's throwaway runners it can't touch Aether's database or secrets. |
| What happens if tests fail? | The `test` job fails, `build` never starts (`needs`), no image exists, Aether records "failed" with the reason. Nothing can be deployed because there is no image, and `failed` can't move to `deploying`. |
| Why tag with the commit SHA and not `latest`? | `latest` changes meaning over time; you can't tell what runs or roll back reliably. A SHA is unique and traceable to the code. |
| What if someone clicks "Re-run" on GitHub? | Same run ID, new `run_attempt`: Aether records a new deployment and keeps the old failed one. History is never rewritten. |
| What if Aether is down during a build? | Nothing is lost: on the next poll it sees the finished run. A build that dropped off the latest page is looked up by ID. |
| How does Aether call GitHub as the user? | With the user's OAuth token, stored AES-GCM encrypted. It expires after 8 hours; Aether refreshes it under a row lock because refresh tokens are single-use. |
| What does `distroless` mean? | An image with only the app and its runtime files: no shell, no package manager, so less to attack and smaller to pull. |

## S3–S5

Added as each step is built: Kubernetes Deployments/Services/probes/rolling updates, GitOps and
Argo CD, RBAC, Prometheus and PromQL, Grafana.
