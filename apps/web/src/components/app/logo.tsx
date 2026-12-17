import { cn } from "@/lib/utils";

// Mark: three stacked layers (source → image → cluster) drawn as offset rhombi.
export function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" aria-hidden className={cn("size-6", className)}>
      <path d="M16 4 28 10 16 16 4 10Z" fill="currentColor" className="text-primary" />
      <path d="M4 15.5 16 21.5 28 15.5" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinejoin="round" className="text-primary/70" />
      <path d="M4 21 16 27 28 21" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinejoin="round" className="text-primary/40" />
    </svg>
  );
}

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2 font-semibold tracking-tight", className)}>
      <LogoMark />
      <span>Aether</span>
    </span>
  );
}
