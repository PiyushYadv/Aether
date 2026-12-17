"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { Logo } from "@/components/app/logo";
import { ErrorState } from "@/components/app/states";
import { useWorkspaces } from "@/lib/queries";

// Entry point after sign-in: open the personal workspace (always first in the list).
export default function DashboardRedirect() {
  const router = useRouter();
  const { data, error, refetch } = useWorkspaces();
  useEffect(() => {
    if (data?.[0]) router.replace(`/w/${data[0].id}`);
  }, [data, router]);

  return (
    <div className="flex min-h-svh flex-col items-center justify-center gap-6 px-4">
      <Logo className="text-lg" />
      {error ? <ErrorState error={error} onRetry={() => refetch()} className="w-full max-w-md" /> : <p className="text-sm text-muted-foreground">Opening your workspace…</p>}
    </div>
  );
}
