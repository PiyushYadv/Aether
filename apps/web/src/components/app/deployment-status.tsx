import { CheckCircle2, CircleDashed, Loader2, Package, Rocket, XCircle } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import type { DeploymentStatus } from "@/lib/types";
import { cn } from "@/lib/utils";

const styles: Record<DeploymentStatus, { label: string; icon: React.ComponentType<{ className?: string }>; className: string; hint: string }> = {
  building: { label: "Building", icon: Loader2, className: "border-info/30 bg-info/10 text-info [&_svg]:animate-spin", hint: "GitHub Actions is running the tests and building the image." },
  built: { label: "Built", icon: Package, className: "border-primary/30 bg-primary/10 text-primary", hint: "Tests passed and the image is in the registry. Not deployed yet." },
  deploying: { label: "Deploying", icon: Rocket, className: "border-warning/30 bg-warning/10 text-warning", hint: "The new image tag is committed to the GitOps repo; Argo CD is rolling it out to Kubernetes." },
  healthy: { label: "Healthy", icon: CheckCircle2, className: "border-success/30 bg-success/10 text-success", hint: "Every replica runs this image and passes its health check." },
  failed: { label: "Failed", icon: XCircle, className: "border-destructive/30 bg-destructive/10 text-destructive", hint: "Stopped. The reason is shown under the commit." },
};

export function DeploymentStatusBadge({ status }: { status: DeploymentStatus }) {
  const s = styles[status] ?? { label: status, icon: CircleDashed, className: "", hint: "" };
  return (
    <Badge variant="outline" className={cn("gap-1", s.className)} title={s.hint}>
      <s.icon className="size-3" />
      {s.label}
    </Badge>
  );
}
