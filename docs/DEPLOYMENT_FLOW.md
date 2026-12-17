# Deployment Flow

> **Built so far (S1–S4):** everything on this page. Verified live on 2026-12-17 with
> `PiyushYadv/hello-go` on a local Kind cluster.

## From push to running pods

```mermaid
sequenceDiagram
    autonumber
    actor Dev
    participant GH as GitHub
    participant CI as GitHub Actions
    participant A as Aether
    participant G as GitOps repo
    participant Argo as Argo CD
    participant K as Kubernetes
    Dev->>GH: git push main
    GH->>CI: run aether.yml
    CI->>CI: run tests → docker build → push ghcr.io/owner/repo:<sha>
    loop every 20 s (or "Check now")
        A->>GH: list runs of aether.yml on main
    end
    A->>A: new run seen → deployment "building"
    alt run failed (tests or build)
        A->>GH: which job failed?
        A->>A: "failed" with the reason: nothing is deployed
    else run succeeded
        A->>A: "built" (image is in GHCR)
        A->>G: commit apps/<namespace>/values.yaml: image.tag = <sha>
        A->>A: "deploying" (only after the commit exists)
        Argo->>G: notices the new commit (checks every 30 s)
        Argo->>K: rolling update of the Deployment
        loop every 5 s
            A->>K: read Deployment and Pods (read-only)
        end
        A->>A: "healthy", or "failed" with the reason
    end
```

1. **Test and build** run on GitHub's runners, never inside Aether. The workflow only pushes an
   image if the tests passed.
2. **Image tag = commit SHA.** Every commit has its own image, so "which code is running" and
   "roll back to X" are always exact.
3. **Aether writes Git, not the cluster.** The GitOps repo is the desired state; Argo CD makes the
   cluster match it. Git history is the deployment history.
4. **Health** means Kubernetes' readiness probe (the project's health-check path) passes on every
   replica of the new version.

## Deploying (S3)

**What Aether commits.** One file per project, `apps/<namespace>/values.yaml` in the GitOps
repository, through the GitHub Contents API with the owner's token:

```yaml
# Managed by Aether: every deploy and rollback rewrites this file. Do not edit by hand.
image:
  repository: "ghcr.io/piyushyadv/hello-go"
  tag: "f1822a84560f44f15690181b23b4b2915545346c"
port: 8080
replicas: 1
healthCheckPath: "/healthz"
resources:
  cpuMillicores: 250
  memoryMiB: 256
```

Argo CD's ApplicationSet turns each `apps/<namespace>/` folder into an Application that renders
`charts/app` (one Deployment, one Service) with these values into that namespace. Project
settings (port, replicas, …) reach the cluster with the next deploy.

**Which build is deployed.** The newest `built` deployment that nothing newer has been deployed
over. One rollout per project at a time: a build that finishes while another rollout runs waits,
and starts when that one ends. Builds that were skipped for a newer one stay `built`. A partial
unique index in the database refuses a second `deploying` row for a project.

**Order of operations.** Commit first, then move `built → deploying` with the commit's SHA. If the
commit fails (GitHub App not installed on the GitOps repo, GitHub down), the deployment stays
`built`, the dashboard shows the problem, and the next poll retries.

**When it is healthy.** The watcher reads the Deployment `app` and its pods every 5 s:

| Kubernetes says | Aether concludes |
|---|---|
| No Deployment, or it still has the old image | Waiting for Argo CD |
| `observedGeneration < generation` | Waiting for Kubernetes to start |
| All replicas updated and available, no old pods left | **healthy** |
| `Progressing=False`, reason `ProgressDeadlineExceeded` (no progress for 120 s) | **failed**, with the reason read from the new pods |
| Nothing conclusive after `ROLLOUT_TIMEOUT` (10 min) | **failed**, "did not finish within 10m" |

Reasons Aether recognises: image has no build for the cluster's CPU, image not allowed or missing,
app keeps crashing (restart count, exit code), image runs as root or sets a non-numeric `USER`,
health check not passing. The chart uses `maxUnavailable: 0`, so on a failed rollout the previous
version keeps serving and the message says so.

**Deleting a project** deletes its `apps/<namespace>/` folder (one commit); Argo CD then deletes the
Application, Deployment and Service. If GitHub refuses, the project is kept. The empty namespace
is left behind.

## Rollback (S4)

Pick an earlier deployment that was healthy → **Roll back** → Aether commits its image tag to the
GitOps repo → Argo CD rolls it out → the watcher marks it healthy or failed. Same path as a
deploy; nothing is rebuilt.

- The new deployment has kind `rollback`, `rollback_of` = the deployment it restores, and starts
  at `deploying` (its image was tested and built before).
- Refused (with the reason): while another rollout runs, to the version already running, to a
  version that was never healthy, and when deploying is off.
- It stays until the next push is built: the poller never deploys an older build over it.
- To go forward again, roll back to the newer healthy version (it also has the button).

**One deploy action at a time.** Both the poller's deploy and a rollback run inside a database
transaction that first takes `pg_advisory_xact_lock` for the project. A rollback click and a
poll can't interleave; the unique index on `status = 'deploying'` is a second guard.

## How polling stays correct

- **Idempotent:** a run is inserted with `ON CONFLICT (project_id, workflow_run_id, run_attempt)
  DO NOTHING`, so seeing it on every poll creates one row.
- **Compare-and-set:** a status change is `UPDATE … WHERE id = $1 AND status = <expected>`, so a
  late or repeated update cannot move a deployment twice or backwards.
- **Nothing gets stuck:** a deployment still `building` whose run is not in the latest page is
  looked up by run attempt; if the run was deleted, the deployment fails with that reason.
- **Re-runs:** "Re-run" on GitHub keeps the run ID and increments `run_attempt`; each attempt is
  its own deployment, so a failed attempt stays failed.
- **Only new pushes:** runs created before the project was added to Aether are ignored.
- **Cost:** one GitHub API call per project per poll (two when a build failed, to find which job),
  made with the owner's token: about 180 calls/hour per project against GitHub's 5000/hour.

## Deployment statuses

```mermaid
stateDiagram-v2
    [*] --> building: push
    [*] --> deploying: rollback
    building --> built: tests passed, image pushed
    building --> failed: tests or build failed
    built --> deploying: tag committed to GitOps
    built --> failed: deploy could not start
    deploying --> healthy: all replicas ready
    deploying --> failed: not ready in time
    healthy --> [*]
    failed --> [*]
```

`CanTransition(from, to)` allows only these arrows. `building → deploying` and
`failed → anything` are impossible, which is how "a failed build is never deployed" is enforced in
code, not just by convention. Tests: `state_test.go` (100% coverage).
