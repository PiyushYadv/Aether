import { ArrowRight, Box, GitBranch, GitCommitHorizontal, ShieldCheck, Activity, RotateCcw, FlaskConical, ScanSearch } from "lucide-react";
import Link from "next/link";

import { Logo } from "@/components/app/logo";
import { Button } from "@/components/ui/button";

const pipeline = [
  { icon: GitCommitHorizontal, label: "Push", detail: "Commit to a tracked branch" },
  { icon: FlaskConical, label: "Test & scan", detail: "Tests and Gitleaks on GitHub runners" },
  { icon: Box, label: "Build", detail: "Image built, Trivy-gated, pushed to GHCR" },
  { icon: GitBranch, label: "GitOps", detail: "Digest committed to the desired state" },
  { icon: Activity, label: "Reconcile", detail: "Argo CD rolls it out to Kubernetes" },
];

const features = [
  {
    icon: ShieldCheck,
    title: "Nothing untrusted runs on the platform",
    body: "Builds happen on isolated GitHub Actions runners. Aether only reads results, so a malicious Dockerfile never executes next to platform credentials.",
  },
  {
    icon: GitBranch,
    title: "Git is the source of truth",
    body: "Every release is a commit to a GitOps repository, applied by Argo CD. What runs is always what Git says, and history is an audit trail.",
  },
  {
    icon: RotateCcw,
    title: "Rollback is a commit",
    body: "Returning to a known-good release rewrites one image digest in Git. Loop protection stops a failing release from bouncing back and forth.",
  },
  {
    icon: ScanSearch,
    title: "Gates that fail closed",
    body: "Failing tests, leaked secrets or vulnerabilities above your threshold stop the pipeline. A failed gate is a failed deployment, never a warning.",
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
            Connect a repository and Aether wires up CI, image scanning, GitOps and rollouts for you, without anyone writing a Kubernetes manifest.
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
          <span>Go · PostgreSQL · Kubernetes · Argo CD</span>
        </div>
      </footer>
    </div>
  );
}
