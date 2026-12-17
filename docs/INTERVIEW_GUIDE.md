# Interview Guide

How to explain Aether, step by step. Each section grows as a step is built. Answer in your own
words; the bullets are what a good answer contains.

## The 30-second pitch

"Aether is a small deployment platform I built. When I push code, GitHub Actions runs the tests
and builds a Docker image tagged with the commit SHA. Aether sees the successful build, writes that
tag into a GitOps repository, and Argo CD deploys it to Kubernetes. Aether watches the rollout,
keeps deployment history, shows logs and Prometheus metrics, and rolls back by writing an older tag
to Git. The backend is Go with PostgreSQL, the dashboard is Next.js."

Be honest about status: today sign-in, projects, CI, CD to a local cluster, logs, rollback and metrics are done (S1–S5), and EKS Terraform is written and tested offline but not applied (S6); say which later steps are finished at the time of the interview.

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

## S3: CD with GitOps

### What to explain

**Kubernetes objects in the chart.** A **Deployment** says "run N copies (pods) of this image";
Kubernetes keeps that true, restarting crashed pods. It does this through a **ReplicaSet** per
version. A **Service** gives the pods one stable address and load-balances across the ready ones.
A **namespace** is a folder for objects; each Aether project gets its own.

**Probes.** The **readiness** probe (GET the health path every 5 s) decides whether a pod gets
traffic. The **liveness** probe restarts a pod whose health check keeps failing. They are
different questions: "can you serve right now?" vs "are you stuck?".

**Rolling update.** On a new image, Kubernetes starts one new pod (`maxSurge: 1`), waits until it
is ready, then stops an old one; `maxUnavailable: 0` means it never removes an old pod first. If
the new pods never get ready, the old ones keep serving. After `progressDeadlineSeconds` (120 s)
Kubernetes marks the rollout as failed (`ProgressDeadlineExceeded`).

**GitOps.** The desired state (which image each app runs) lives in a Git repository. A controller
in the cluster (**Argo CD**) keeps comparing the cluster with Git and applies the difference
(`selfHeal` also undoes manual changes). Deploying = making a commit; Git history = deployment
history; rollback = committing an older tag. Aether never runs `kubectl apply`.

**ApplicationSet and AppProject.** The ApplicationSet creates one Argo CD Application per
`apps/<namespace>/` folder, so adding a project needs no cluster change. The AppProject is the
guard rail: apps may only use the GitOps repo, only go into `aether-*` namespaces, and only create
Deployments and Services.

**RBAC.** Aether has a ServiceAccount with a ClusterRole allowing only `get/list/watch` on
Deployments, ReplicaSets, Pods, pod logs and Events. It calls the Kubernetes REST API with that
token. If Aether were compromised, the attacker could look but not change anything or read Secrets.

**How Aether knows it worked.** Every 5 s it reads the Deployment: is the new image in the spec,
has the controller seen it (`observedGeneration`), are all replicas updated and available with no
old pods left → healthy. Kubernetes' own failure condition, or a 10-minute timeout → failed, with
the reason taken from the pods (image pull error, crash loop, health check).

### Stories from the live check (true, and good to tell)

1. **The image was built for the wrong CPU.** GitHub's runners are amd64; Kind on an M-series Mac
   is arm64. The pod failed with "no match for platform in manifest". Fix: build both
   (`platforms: linux/amd64,linux/arm64`), and in the Dockerfile cross-compile Go on the runner's
   own CPU (`FROM --platform=$BUILDPLATFORM`, `GOARCH=$TARGETARCH`) instead of emulating.
2. **The security setting worked.** The chart requires `runAsNonRoot`. The Dockerfile said
   `USER nonroot`, a name, which Kubernetes can't verify, so it refused to start the container.
   Fix: `USER 65532:65532`. `docker run` doesn't check this, which is why it passed locally.
3. **Measure before guessing.** The first healthy rollout took 128 s. Timestamps showed 119 s was
   Argo CD noticing the commit (30 s poll + up to 60 s random jitter), 7 s was Kubernetes. Turning
   the jitter off was the fix (a webhook from GitHub to Argo CD would remove the wait entirely).

### Likely questions

| Question | Points to make |
|---|---|
| Why GitOps instead of `kubectl apply` from Aether? | Aether then needs no write access to the cluster; Git is an audit trail; Argo CD repairs drift; rollback is a commit. |
| What happens if a deploy is bad? | New pods never become ready, old pods keep serving (`maxUnavailable: 0`), Kubernetes reports the deadline, Aether marks it failed with the reason. |
| Readiness vs liveness? | Readiness: send traffic or not. Liveness: restart or not. |
| How do two quick pushes deploy? | One rollout per project at a time (a unique index in Postgres). The newer build waits, then deploys; a build older than what's deployed is never deployed over it. |
| How does Aether talk to Kubernetes? | HTTPS to the API server with a ServiceAccount token, trusting only the cluster's CA. Read-only RBAC. |
| Why is the GitOps repo public? | It contains no secrets (image names, ports, sizes), and Argo CD then needs no Git credentials in the cluster. |
| Why Kind? | A real Kubernetes API in Docker, free, same manifests as EKS. |

## S4: Operate

### What to explain

**Where logs come from.** A container writes to stdout/stderr; the node's container runtime keeps
it in a file; the Kubernetes API serves it at `GET /api/v1/namespaces/<ns>/pods/<pod>/log`. Aether
asks for the last 200 lines (`tailLines`), with timestamps, capped at 256 KiB. `previous=true`
returns the container instance before the last restart: that's where a crash's last words are.
The dashboard re-asks every 5 s; it's a real request each time, not a fake stream.

**Pod status words.** `Running` + ready = serving. `CrashLoopBackOff` = it keeps exiting and
Kubernetes waits longer between restarts. `ImagePullBackOff` = it can't get the image.
`CreateContainerConfigError` = the pod spec can't be applied (e.g. the non-root rule). Restart count
and last exit code tell you how often and how it died.

**Rollback = a Git commit.** Aether writes the older image tag to the same values file; Argo CD
sees the change and does a normal rolling update. No rebuild, no `kubectl`, and the GitOps history
shows "Roll back hello-go to f1822a8" with who and when. Kubernetes even kept the old ReplicaSet
(`revisionHistoryLimit`), so it reused it.

**Why only to healthy versions.** "Healthy" means it passed tests, was built, and ran with passing
health checks. Rolling back to something that never ran would be a deploy of unknown code.

**Concurrency.** A rollback click and the background poller could both try to start a rollout. A
Postgres advisory lock per project makes them take turns; a unique index refuses two rollouts in
progress as a backstop.

### Likely questions

| Question | Points to make |
|---|---|
| Readiness vs liveness again? | Readiness gates traffic and rollouts; liveness restarts a stuck container. Same endpoint here, different consequences. |
| How do you debug a crash-looping pod? | Status shows `CrashLoopBackOff` and the exit code; logs with "before the last restart" show why it exited. |
| Why not `kubectl rollout undo`? | It changes the cluster behind Git's back; Argo CD would put it back (self-heal). In GitOps, Git is the source of truth, so rollback is a commit. |
| What happens to a rollback when you push again? | The next successful build deploys normally; until then the rollback stays. |
| Can a user read another app's logs? | No: the project owner check (404 otherwise), and the pod must belong to the project's app in its namespace. Aether's role can read logs but never Secrets or write anything. |
| What is an advisory lock? | A named lock in Postgres that the app chooses to take; `_xact_` releases it at commit or rollback, so it can't leak. |

## S5: Monitor

### What to explain

**Pull, not push.** Prometheus asks each target for `/metrics` every 15 s (a "scrape") and stores
the numbers as time series: a metric name, labels (`namespace`, `pod`, `container`) and
timestamped values. The app sends nothing.

**Where the numbers come from.** CPU and memory: cAdvisor, built into the kubelet on every node,
measures every container. Restarts and replica counts: kube-state-metrics reads Kubernetes objects
and exposes them as metrics. The demo app needs no code for any of this.

**Counters vs gauges.** `container_cpu_usage_seconds_total` only goes up (CPU seconds used so far):
`rate(...[1m])` turns it into "cores used right now". Memory working set is a gauge: read it as is.
Working set is what the OOM killer compares with the limit, so that's what the chart shows.

**The queries Aether runs** (namespace filled in by Aether, never by the user):

```promql
max(rate(container_cpu_usage_seconds_total{namespace="…", container="app"}[1m]))   # busiest pod's CPU
max(container_memory_working_set_bytes{namespace="…", container="app"})            # busiest pod's memory
kube_pod_container_status_restarts_total{namespace="…", container="app"}          # restart counters
```

Restarts: Aether subtracts consecutive samples itself instead of `increase()`, which extrapolates
and can show 1.33 restarts.

**How Aether reaches Prometheus.** Through the Kubernetes API server's service proxy, with the
same read-only token. RBAC allows `get` on `services/proxy` for exactly one Service. No new port,
no new password, and POST requests are refused by RBAC.

**Grafana** reads the same Prometheus. Its dashboard is a ConfigMap that a sidecar loads,
so it lives in Git like everything else.

**A real finding.** Grafana got OOM-killed at the 256 MiB limit picked up front. The metrics showed
it needs ~255 MiB at start, so the limit went to 512 MiB: measure, then size.

### Likely questions

| Question | Points to make |
|---|---|
| `rate` vs `irate` vs `increase`? | `rate`: per-second average over the window, smooth. `irate`: last two samples, spiky. `increase`: `rate × window`, extrapolated. |
| Why a 1-minute window? | `rate` needs at least two samples; with a 15 s scrape, 1 m has four, and longer ranges use the step. |
| Requests vs limits? | Request: what the scheduler reserves (the CPU chart's dashed line). Memory limit: above it the container is killed (the memory chart's line). CPU over its limit is only throttled. |
| How would you alert? | Alertmanager plus rules like "restarts in 10 m > 3" or "memory > 90 % of limit". Turned off here to keep the cluster small. |
| Why not store metrics in Postgres? | Prometheus is built for time series (compression, retention, PromQL). Aether only reads. |
| What does Prometheus cost? | Measured: ~400 MiB here, with 2-day retention. |

## S6: Cloud with Terraform

### What to explain

**Infrastructure as code.** The AWS setup is text in Git: reviewable, repeatable, and
destroyable with one command. Terraform compares the code with its **state** (what it created
last time) and with AWS, then shows a **plan**: what it will create, change or delete. `apply`
does it. `destroy` removes everything in the state.

**What gets created and why** (see [CLOUD.md](CLOUD.md)): a VPC with private subnets for the
nodes, one NAT gateway so they can pull images, the EKS control plane, two small nodes, a KMS key
for Secrets, an audit log, and a budget alert.

**How it was tested without spending money.** `validate` (syntax and types), `tflint` (AWS rules
such as valid instance types), and `terraform test` with a mocked AWS provider, which builds the
whole plan with fake API answers. It proves the wiring and the safety rules, not that AWS
accepts it: only a real plan/apply proves that.

**Cost is part of the design.** ~$0.24/hour: control plane $0.10, two nodes $0.08, NAT gateway
$0.045. One NAT gateway instead of two, only the audit log, and no load balancers keep it down.

### Likely questions

| Question | Points to make |
|---|---|
| Why modules? | The community VPC/EKS modules encode hundreds of lines of best practice. Pinned versions; I read their defaults (found that `disk_size` is silently ignored). |
| Where is the state? | Locally (one owner). For a team: S3 with a lock file, so two people can't apply at once. |
| Why private nodes? | Nothing on the internet can reach them; they only go out through the NAT gateway. |
| How does Aether talk to EKS? | Same as Kind: read-only ServiceAccount token, API URL from the Terraform output. Argo CD and the GitOps repo are unchanged. |
| Why not EKS Auto Mode or Fargate? | Managed node groups are the most common setup and easiest to explain; Fargate can't run every add-on and costs more per pod. |
| How do you avoid a surprise bill? | Budget alerts, a documented destroy, and nothing applies automatically. A budget only emails; it doesn't stop anything. |
