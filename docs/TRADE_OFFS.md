# Trade-offs

| Decision | Chosen | Alternative | When the alternative wins |
|---|---|---|---|
| Process layout | One Go binary with background goroutines | Separate worker + job queue (Redis/Asynq) | Long or heavy jobs, many workers, retries with back-off across restarts. Aether's jobs are short "check every N seconds" loops, safe to repeat. |
| Learning about builds | Poll the GitHub Actions API every 20 s | Webhooks | Real-time reaction and many repositories. Webhooks need a public URL (a tunnel on a laptop) and signature checks; polling works anywhere and is easy to reason about. |
| Sign-in state | Encrypted cookie | Server-side store (Redis/DB) | When you need to revoke in-flight logins centrally. For a 10-minute, single-use value, the cookie removes a dependency. |
| Sessions | Server-side sessions, hashed token in an HttpOnly cookie | JWT | Many independent services verifying tokens without a shared DB. Sessions can be revoked instantly (logout really logs out). |
| Rate limiting | In-memory fixed window | Redis-backed | Several API replicas that must share one budget. |
| Ownership | One owner per project | Workspaces with roles (built in the full version) | Teams. The full version on the `full-version` branch has it. |
| Environments | One namespace per project | dev/staging/prod with promotion | Real teams shipping to customers. Out of scope for the simplified version. |
| Deploy mechanism | GitOps (commit tag, Argo CD applies) | Aether calls the Kubernetes API directly | Very small setups. GitOps gives history, rollback by commit and no cluster write access for Aether. |
| Image identity | Tag = commit SHA | Image digest | Strongest immutability guarantee. SHA tags are readable and deterministic; GHCR tags can be overwritten, which is acceptable here. |
| Data access | sqlc (SQL → typed Go) | ORM | Lots of dynamic queries. sqlc keeps every query visible and checked at build time. |
| Frontend data | TanStack Query in client components | Server components fetching | SEO or first-paint critical pages. A dashboard behind sign-in benefits more from caching and refetching. |
