# Demo script (about 2 minutes)

A walkthrough for an interview or a screen share. Every number you say should come from your own
run or from [IMPLEMENTATION_PROGRESS.md](IMPLEMENTATION_PROGRESS.md), never from memory.

## Before you start (5 minutes, not on camera)

```bash
make up-all            # postgres, api, web
make cluster-up        # only if the Kind cluster isn't running (check: kind get clusters)
make monitoring-up     # only if Prometheus isn't installed
```

Open http://localhost:3000, sign in with GitHub, open the project. Have a terminal ready in the
demo app's repository with a small, harmless change staged (for example the greeting text), and
the GitHub Actions tab of that repository open.

## The walkthrough

**0:00 · The problem (15 s).** "Deploying usually means a pile of scripts and `kubectl` by hand.
Aether turns a `git push` into a tested, deployed, observable release, and rollback into one
click."

**0:15 · Push (20 s).** Commit and push the change. "GitHub Actions runs the tests first; only if
they pass does it build an image, tagged with the commit SHA. Aether never runs my code." Switch
to the project page: within ~20 s the new row shows **Building**.

**0:35 · While it builds: the history (25 s).** Point at the failed rows. "This one failed because a
test broke, so no image was built. This one was rolled out but Kubernetes couldn't pull the image;
Aether shows Kubernetes' own reason instead of just 'failed'."

**1:00 · Deploy (25 s).** When the row says **Deploying**: "Aether didn't touch the cluster. It
committed the new tag to the GitOps repo." Open the GitOps commit link. "Argo CD sees the commit
and rolls it out; Aether watches until the new pods pass their readiness probe." Row turns
**Healthy**, "Running now" moves to it.

**1:25 · Operate (20 s).** In "Running in Kubernetes", open **Logs**: real lines from the pod.

![Logs dialog](screenshots/logs.png)

Then **Resource use**: "CPU, memory and restarts from Prometheus. The dashed lines are what the
pod requested and its memory limit."

**1:45 · Rollback (15 s).** Click **Roll back** on the previous version and confirm. "That's a Git
commit with the old tag: nothing is rebuilt, and Git history shows who rolled back and when." It
goes Healthy in about a minute.

**2:00 · Close.** "Go and PostgreSQL backend, Next.js dashboard, GitHub Actions, Argo CD on Kind,
Prometheus and Grafana, and Terraform for EKS that I tested offline but didn't apply, because it
costs about $0.24 an hour."

## If something goes wrong live

| Symptom | What to say / do |
|---|---|
| Row stays **Built** | Deploys are off or the GitOps repo isn't writable; the card says which. That's the safety net working. |
| GitHub Actions is slow | Talk through the history and the rollback first; come back to the new row. |
| "Can't reach Kubernetes" | `kind get clusters`; if the cluster is gone, `make cluster-up`. The dashboard shows an honest state instead of old data. |
| Charts say "Can't reach Prometheus" | `make monitoring-up`. |

## Questions this demo invites

See [INTERVIEW_GUIDE.md](INTERVIEW_GUIDE.md): why GitOps instead of `kubectl apply`, why polling
instead of webhooks, why rollback is a commit, readiness vs liveness, how logs and metrics are
scoped to one project, and what the cloud version would cost.
