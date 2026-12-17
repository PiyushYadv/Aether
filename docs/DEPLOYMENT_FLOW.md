# Deployment Flow

> **Built so far (S2):** steps up to "built": the workflow, polling GitHub, recording builds and
> their outcome. The GitOps commit, Argo CD and rollout watching arrive in S3, rollback in S4.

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
        Note over A,K: S3 from here
        A->>G: commit apps/<project>/values.yaml: image.tag = <sha>
        A->>A: "deploying"
        Argo->>G: notices the new commit
        Argo->>K: rolling update of the Deployment
        A->>K: watch: are all replicas ready with the new image?
        A->>A: "healthy", or "failed" after a timeout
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

## Rollback

Pick an earlier deployment that was healthy → Aether commits its image tag again → Argo CD rolls
it out. A rollback is a new deployment of kind `rollback`; it skips `building` because that image
was already tested and built.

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
    built --> deploying: tag committed to GitOps (S3)
    built --> failed: deploy could not start
    deploying --> healthy: all replicas ready
    deploying --> failed: not ready in time
    healthy --> [*]
    failed --> [*]
```

`CanTransition(from, to)` allows only these arrows. `building → deploying` and
`failed → anything` are impossible, which is how "a failed build is never deployed" is enforced in
code, not just by convention. Tests: `state_test.go` (100% coverage).
