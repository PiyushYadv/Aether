import { Badge } from "@/components/ui/badge";
import type { EnvironmentName, Role } from "@/lib/types";
import { cn } from "@/lib/utils";

const roleStyle: Record<Role, string> = {
  owner: "border-primary/30 bg-primary/10 text-primary",
  developer: "border-info/30 bg-info/10 text-info",
  viewer: "border-border bg-muted text-muted-foreground",
};

export function RoleBadge({ role }: { role: Role }) {
  return (
    <Badge variant="outline" className={cn("capitalize", roleStyle[role])}>
      {role}
    </Badge>
  );
}

const envStyle: Record<EnvironmentName, string> = {
  development: "bg-info",
  staging: "bg-warning",
  production: "bg-success",
};

export function EnvironmentLabel({ name, className }: { name: EnvironmentName; className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2 capitalize", className)}>
      <span className={cn("size-2 rounded-full", envStyle[name])} />
      {name}
    </span>
  );
}
