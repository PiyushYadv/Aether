"use client";

import { ErrorState } from "@/components/app/states";

export default function WorkspaceError({ error, reset }: { error: Error; reset: () => void }) {
  return <ErrorState error={error} onRetry={reset} className="mx-auto mt-10 max-w-xl" />;
}
