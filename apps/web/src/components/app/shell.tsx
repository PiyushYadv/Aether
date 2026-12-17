"use client";

import { FolderGit2, LayoutGrid, LogOut, Menu, Plus, X } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { Logo } from "@/components/app/logo";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { errorMessage } from "@/lib/api";
import { useLogout, useMe, useProjects } from "@/lib/queries";
import { cn } from "@/lib/utils";

export function AppShell({ children }: { children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  const pathname = usePathname();
  const [lastPath, setLastPath] = useState(pathname);
  if (pathname !== lastPath) {
    // Close the mobile menu after navigating.
    setLastPath(pathname);
    setOpen(false);
  }

  return (
    <div className="flex min-h-svh">
      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-40 flex w-64 flex-col border-r bg-sidebar transition-transform md:sticky md:top-0 md:h-svh md:translate-x-0",
          open ? "translate-x-0" : "-translate-x-full",
        )}
      >
        <div className="flex h-14 items-center justify-between px-4">
          <Link href="/dashboard" aria-label="Aether home">
            <Logo />
          </Link>
          <Button variant="ghost" size="icon-sm" className="md:hidden" onClick={() => setOpen(false)} aria-label="Close menu">
            <X />
          </Button>
        </div>
        <SidebarNav />
        <div className="mt-auto border-t p-3">
          <UserMenu />
        </div>
      </aside>
      {open && <div className="fixed inset-0 z-30 bg-black/50 md:hidden" onClick={() => setOpen(false)} />}

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-20 flex h-14 items-center gap-3 border-b bg-background/80 px-4 backdrop-blur md:hidden">
          <Button variant="ghost" size="icon-sm" onClick={() => setOpen(true)} aria-label="Open menu">
            <Menu />
          </Button>
          <Logo />
        </header>
        <main className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 sm:px-8">{children}</main>
      </div>
    </div>
  );
}

function SidebarNav() {
  const pathname = usePathname();
  const { data: projects } = useProjects();
  const item = (href: string, label: string, Icon: React.ComponentType<{ className?: string }>, exact = false) => {
    const active = exact ? pathname === href : pathname === href || pathname.startsWith(href + "/");
    return (
      <Link
        href={href}
        className={cn(
          "flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-sm transition-colors",
          active ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground" : "text-muted-foreground hover:bg-sidebar-accent/60 hover:text-foreground",
        )}
      >
        <Icon className="size-4" />
        <span className="truncate">{label}</span>
      </Link>
    );
  };

  return (
    <nav className="mt-4 flex flex-col gap-0.5 overflow-y-auto px-3">
      {item("/dashboard", "Overview", LayoutGrid, true)}
      <div className="mt-5 mb-1 flex items-center justify-between px-2.5">
        <span className="text-xs font-medium tracking-wide text-muted-foreground uppercase">Projects</span>
        <Link href="/projects/new" className="rounded p-0.5 text-muted-foreground hover:bg-sidebar-accent hover:text-foreground" aria-label="New project">
          <Plus className="size-3.5" />
        </Link>
      </div>
      {projects?.length === 0 && <p className="px-2.5 py-1 text-xs text-muted-foreground">No projects yet</p>}
      {projects?.map((p) => (
        <div key={p.id}>{item(`/projects/${p.id}`, p.name, FolderGit2)}</div>
      ))}
    </nav>
  );
}

function UserMenu() {
  const { data: me } = useMe();
  const logout = useLogout();
  const signOut = async () => {
    try {
      await logout.mutateAsync();
      // Full reload on purpose: drops every cached query and preserved route of this user.
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination
      window.location.assign("/login");
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button className="flex w-full items-center gap-2.5 rounded-lg px-2 py-1.5 text-left hover:bg-sidebar-accent">
          <Avatar className="size-7">
            {me?.avatar_url && <AvatarImage src={me.avatar_url} alt="" />}
            <AvatarFallback className="text-xs uppercase">{me?.name.slice(0, 2) ?? ".."}</AvatarFallback>
          </Avatar>
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm font-medium">{me?.name || me?.login}</span>
            <span className="block truncate text-xs text-muted-foreground">{me?.login}</span>
          </span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" side="top" className="w-56">
        {me?.is_dev_account && (
          <>
            <DropdownMenuLabel className="text-xs font-normal text-warning">Local development account</DropdownMenuLabel>
            <DropdownMenuSeparator />
          </>
        )}
        <DropdownMenuItem onSelect={signOut} disabled={logout.isPending}>
          <LogOut /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
