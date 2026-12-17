# Archive: the full version of Aether

Aether is being built in two stages:

1. **Now: the simplified version** on `main` ([../IMPLEMENTATION_PLAN.md](../IMPLEMENTATION_PLAN.md)).
   Small enough to explain end to end in a fresher DevOps interview.
2. **Later: the full version**, once the DevOps fundamentals are comfortable.

Nothing from the full version is lost:

| What | Where |
|---|---|
| The original request (multi-tenant platform, GitHub App, OIDC callbacks, Asynq, state machine, DevSecOps, EKS) | [FULL_VERSION_PROMPT.md](FULL_VERSION_PROMPT.md) |
| The full implementation plan (ADRs, schema, API, state machine, 7 phases) | [FULL_VERSION_PLAN.md](FULL_VERSION_PLAN.md) |
| Code: Phase 1 complete, Phase 2 backend built and tested (paused) | git branch `full-version` |

To resume the full version: `git switch full-version`, read `docs/IMPLEMENTATION_PROGRESS.md` there,
and continue Phase 2 (dashboard pages, actionlint, live GitHub test).
