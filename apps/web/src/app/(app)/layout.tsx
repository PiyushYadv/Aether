import { Suspense } from "react";

import { AppShell } from "@/components/app/shell";
import { Skeleton } from "@/components/ui/skeleton";

// Signed-in pages share the sidebar shell. Pages read the project ID with useParams,
// which with Cache Components must sit inside a Suspense boundary: the static shell
// prerenders this skeleton and the real UI streams in.
export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <Suspense fallback={<ShellSkeleton />}>
      <AppShell>{children}</AppShell>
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
