import { ArrowRight, Box, GitBranch, GitCommitHorizontal, ShieldCheck, Activity, RotateCcw, FlaskConical, LineChart } from "lucide-react";
import Link from "next/link";

import { Logo } from "@/components/app/logo";
import { Button } from "@/components/ui/button";

const pipeline = [
  { icon: GitCommitHorizontal, label: "Push", detail: "Commit to a tracked branch" },
  { icon: FlaskConical, label: "Test", detail: "Your tests run on GitHub Actions" },
  { icon: Box, label: "Build", detail: "Docker image pushed to GHCR, tagged by commit" },
  { icon: GitBranch, label: "GitOps", detail: "Aether commits the new tag to Git" },
  { icon: Activity, label: "Deploy", detail: "Argo CD rolls it out to Kubernetes" },
];

const features = [
  {
    icon: ShieldCheck,
    title: "Nothing untrusted runs on the platform",
    body: "Tests and builds run on GitHub Actions runners. Aether only reads the results, and a build whose tests fail is never deployed.",
  },
  {
    icon: GitBranch,
    title: "Git is the source of truth",
    body: "Every release is a commit to a GitOps repository, applied by Argo CD. What runs is always what Git says, and history is an audit trail.",
  },
  {
    icon: RotateCcw,
    title: "Rollback is a commit",
    body: "Going back to a version that worked means writing its image tag to Git again. Argo CD does the rest, exactly like a normal deploy.",
  },
  {
    icon: LineChart,
    title: "See what is running",
    body: "Deployment history, pod status, logs and Prometheus metrics for every project, with Grafana one click away.",
  },
];

export default function Landing() {
  return (
    <div className="min-h-svh">
      <header className="mx-auto flex h-16 max-w-6xl items-center justify-between px-6">
        <Logo />
        <nav className="flex items-center gap-2">
          <Button variant="ghost" asChild>
            <a href="#how-it-works">How it works</a>
          </Button>
          <Button asChild>
            <Link href="/login">Sign in</Link>
          </Button>
        </nav>
      </header>

      <section className="relative overflow-hidden border-b">
        <div className="bg-grid pointer-events-none absolute inset-0 [mask-image:radial-gradient(ellipse_at_top,black,transparent_70%)]" />
        <div className="relative mx-auto max-w-6xl px-6 pt-20 pb-24">
          <p className="mb-5 inline-flex items-center gap-2 rounded-full border bg-card px-3 py-1 text-xs text-muted-foreground">
            <span className="size-1.5 rounded-full bg-primary" /> Internal developer platform
          </p>
          <h1 className="max-w-3xl text-4xl font-semibold tracking-tight text-balance sm:text-6xl">
            From <span className="text-primary">git push</span> to a healthy Kubernetes service.
          </h1>
          <p className="mt-6 max-w-2xl text-lg text-muted-foreground text-pretty">
            Push code and Aether takes it from a GitHub Actions build to a running Kubernetes service through GitOps, then shows you its health, logs and metrics.
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <Button size="lg" asChild>
              <Link href="/login">
                Get started <ArrowRight />
              </Link>
            </Button>
            <Button size="lg" variant="outline" asChild>
              <a href="#how-it-works">How it works</a>
            </Button>
          </div>

          <ol id="how-it-works" className="mt-20 grid gap-3 sm:grid-cols-5">
            {pipeline.map((s, i) => (
              <li key={s.label} className="relative rounded-xl border bg-card/80 p-4 backdrop-blur">
                <div className="flex items-center gap-2">
                  <span className="font-mono text-xs text-muted-foreground">0{i + 1}</span>
                  <s.icon className="size-4 text-primary" />
                </div>
                <div className="mt-3 font-medium">{s.label}</div>
                <div className="mt-1 text-sm text-muted-foreground">{s.detail}</div>
              </li>
            ))}
          </ol>
        </div>
      </section>

      <section className="mx-auto grid max-w-6xl gap-px overflow-hidden px-6 py-20 sm:grid-cols-2">
        {features.map((f) => (
          <div key={f.title} className="p-6">
            <f.icon className="size-5 text-primary" />
            <h3 className="mt-4 font-medium">{f.title}</h3>
            <p className="mt-2 text-sm text-muted-foreground">{f.body}</p>
          </div>
        ))}
      </section>

      <footer className="border-t">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-6 text-sm text-muted-foreground">
          <Logo className="text-foreground" />
          <span>Go · Next.js · GitHub Actions · Kubernetes · Argo CD · Prometheus</span>
        </div>
      </footer>
    </div>
  );
}
