import { Suspense } from "react";

import { WorkspaceShell } from "@/components/app/shell";
import { Skeleton } from "@/components/ui/skeleton";

// The workspace ID is only known at request time, and the shell and pages read it with
// useParams. With Cache Components that must sit inside a Suspense boundary, so the
// static shell prerenders this skeleton and the real UI streams in.
export default function WorkspaceLayout({ children }: LayoutProps<"/w/[workspaceId]">) {
  return (
    <Suspense fallback={<ShellSkeleton />}>
      <WorkspaceShell>{children}</WorkspaceShell>
    </Suspense>
  );
}

function ShellSkeleton() {
  return (
    <div className="flex min-h-svh">
      <div className="hidden w-64 border-r bg-sidebar md:block" />
      <div className="flex-1 space-y-4 px-8 py-8">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-40 w-full" />
      </div>
    </div>
  );
}
