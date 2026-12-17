# Deployment Flow

> Status: the state machine below is **implemented and unit-tested** (`backend/internal/deployments/state.go`).
> The pipeline that drives it arrives in Phases 2–4. See [IMPLEMENTATION_PROGRESS.md](IMPLEMENTATION_PROGRESS.md).

## End-to-end sequence (target design)

```mermaid
sequenceDiagram
    autonumber
    actor Dev as Developer
    participant GH as GitHub
    participant GHA as GitHub Actions runner
    participant API as Aether API
    participant W as Aether worker
    participant PG as PostgreSQL
    participant GO as GitOps repo
    participant Argo as Argo CD
    participant K8s as Kubernetes

    Dev->>GH: git push main
    GH->>API: webhook push (HMAC signed)
    API->>API: verify signature, dedupe X-GitHub-Delivery
    API->>PG: INSERT deployment (queued), idempotency key = project+env+sha
    API-->>GH: 202
    GH->>GHA: run aether.yml for the same push
    GHA->>API: POST /pipeline/events (OIDC JWT) stage=testing
    API->>PG: transition queued→testing
    GHA->>GHA: tests ‖ gitleaks → docker build → trivy → push to GHCR
    GHA->>API: stage events … publishing succeeded, image digest
    API->>W: enqueue gitops:update (unique per deployment)
    W->>GO: commit values file: image digest
    W->>PG: updating_gitops→syncing
    Argo->>GO: poll / webhook, detect new commit
    Argo->>K8s: apply Deployment (rolling update)
    W->>Argo: watch sync status
    W->>K8s: watch rollout and readiness (client-go, read-only)
    W->>PG: syncing→deploying→healthy (or failed)
    API-->>Dev: SSE status events to dashboard
```

## State machine

```mermaid
stateDiagram-v2
    [*] --> queued
    queued --> testing
    queued --> updating_gitops: rollback deployments skip CI
    testing --> building
    building --> security_scanning
    security_scanning --> publishing
    publishing --> updating_gitops
    updating_gitops --> syncing
    syncing --> deploying
    deploying --> healthy

    queued --> cancelled
    testing --> cancelled
    building --> cancelled
    security_scanning --> cancelled
    publishing --> cancelled

    queued --> failed
    testing --> failed
    building --> failed
    security_scanning --> failed
    publishing --> failed
    updating_gitops --> failed
    syncing --> failed
    deploying --> failed

    failed --> rolled_back
    healthy --> [*]
    cancelled --> [*]
    rolled_back --> [*]
```

### Rules

| Rule | Reason |
|---|---|
| Only the transitions above are legal; anything else returns `ErrInvalidTransition` | A late or duplicated CI event (for example `testing` arriving after `building`) must not move a deployment backwards. |
| Re-applying the current state is a no-op, not an error (`Transition(s, s)` → `ErrNoop`) | Webhooks and jobs are delivered at least once; the second delivery should be harmless. |
| `cancelled` is only reachable before `updating_gitops` | Once Git has changed, Argo CD may already be rolling out. Undoing that is a rollback, not a cancel. |
| `rolled_back` is only reachable from `failed` | It records that a failed release was reverted. A manual rollback away from a healthy release creates a new `rollback` deployment; the old row stays `healthy` in history. |
| Rollback deployments go `queued → updating_gitops` directly | Their image already passed CI and security gates when it was first released. |
| A database transition is `UPDATE deployments SET status=$new WHERE id=$id AND status=$expected` | Optimistic concurrency: if two workers race, exactly one update affects a row; the other sees 0 rows and stops. |
| Every applied transition inserts a row into `deployment_transitions` | Full audit trail and durations per stage. |

### Stage mapping to the CI workflow

| State | What is happening | Who reports it |
|---|---|---|
| `queued` | Deployment row created, waiting for the workflow run | Aether (webhook or manual trigger) |
| `testing` | Unit tests and Gitleaks secret scan, in parallel jobs | Workflow callback |
| `building` | `docker build` | Workflow callback |
| `security_scanning` | Trivy scan of the built image against the severity policy | Workflow callback |
| `publishing` | Push to GHCR, record the immutable digest | Workflow callback |
| `updating_gitops` | Worker commits the digest to the GitOps repository | Aether worker |
| `syncing` | Argo CD applying the commit | Aether worker watching Argo CD |
| `deploying` | Rolling update in progress, waiting for readiness | Aether worker watching Kubernetes |
| `healthy` | All replicas ready on the new image | Aether worker |
