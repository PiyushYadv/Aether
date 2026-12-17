# Deployment Flow

> Built in steps S2–S4. Today (S1) only the **status rules** below exist, as tested code in
> `backend/internal/deployments/state.go`. Everything else on this page is the design being built.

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
    loop every 20 s
        A->>GH: list workflow runs on main
    end
    A->>A: new run seen → deployment "building"
    alt run failed (tests or build)
        A->>A: "failed": nothing is deployed
    else run succeeded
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

## Deployment statuses (implemented, S1)

```mermaid
stateDiagram-v2
    [*] --> building: push
    [*] --> deploying: rollback
    building --> deploying: run succeeded, tag committed
    building --> failed: tests or build failed
    deploying --> healthy: all replicas ready
    deploying --> failed: not ready in time
    healthy --> [*]
    failed --> [*]
```

`CanTransition(from, to)` allows only these arrows. In particular `failed → deploying` is
impossible, which is how "a failed build is never deployed" is enforced in code, not just by
convention. Tests: `state_test.go` (100% coverage).
