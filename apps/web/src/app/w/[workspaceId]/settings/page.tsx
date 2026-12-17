"use client";

import { ScrollText, Trash2, UserPlus, Users } from "lucide-react";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { RoleBadge } from "@/components/app/badges";
import { EmptyState, ErrorState, FieldError, PageHeader } from "@/components/app/states";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ApiError, errorMessage } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import {
  can,
  useAddMember,
  useAudit,
  useDeleteWorkspace,
  useMe,
  useMembers,
  useRemoveMember,
  useUpdateMember,
  useUpdateWorkspace,
  useWorkspace,
} from "@/lib/queries";
import type { Role, Workspace } from "@/lib/types";

const ROLES: Role[] = ["owner", "developer", "viewer"];

export default function SettingsPage() {
  const { workspaceId } = useParams<{ workspaceId: string }>();
  const ws = useWorkspace(workspaceId);
  if (ws.error) return <ErrorState error={ws.error} onRetry={() => ws.refetch()} />;
  if (!ws.data) return <Skeleton className="h-96" />;

  return (
    <div className="space-y-8">
      <PageHeader title="Workspace settings" description={ws.data.name} />
      <Tabs defaultValue="general">
        <TabsList>
          <TabsTrigger value="general">General</TabsTrigger>
          <TabsTrigger value="members">Members</TabsTrigger>
          {can(ws.data, "audit:read") && <TabsTrigger value="audit">Audit log</TabsTrigger>}
        </TabsList>
        <TabsContent value="general" className="mt-6">
          <GeneralTab ws={ws.data} key={ws.data.name} />
        </TabsContent>
        <TabsContent value="members" className="mt-6">
          <MembersTab ws={ws.data} />
        </TabsContent>
        {can(ws.data, "audit:read") && (
          <TabsContent value="audit" className="mt-6">
            <AuditTab ws={ws.data} />
          </TabsContent>
        )}
      </Tabs>
    </div>
  );
}

function GeneralTab({ ws }: { ws: Workspace }) {
  const router = useRouter();
  const update = useUpdateWorkspace(ws.id);
  const del = useDeleteWorkspace(ws.id);
  const [name, setName] = useState(ws.name);
  const [confirm, setConfirm] = useState(false);
  const [confirmText, setConfirmText] = useState("");
  const canManage = can(ws, "workspace:manage");
  const fieldErr = update.error instanceof ApiError ? update.error.fields.name : undefined;

  return (
    <div className="space-y-6">
      <Card>
        <CardHeader>
          <CardTitle>Workspace</CardTitle>
          <CardDescription>Slug <span className="font-mono">{ws.slug}</span> · created {formatDateTime(ws.created_at)}</CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="flex max-w-lg items-end gap-3"
            onSubmit={async (e) => {
              e.preventDefault();
              try {
                await update.mutateAsync(name);
                toast.success("Workspace renamed");
              } catch (err) {
                if (!(err instanceof ApiError && err.fields.name)) toast.error(errorMessage(err));
              }
            }}
          >
            <div className="flex-1 space-y-1.5">
              <Label htmlFor="ws-name">Name</Label>
              <Input id="ws-name" value={name} disabled={!canManage} onChange={(e) => setName(e.target.value)} maxLength={64} aria-invalid={!!fieldErr} />
              <FieldError message={fieldErr} />
            </div>
            {canManage && (
              <Button type="submit" disabled={name.trim() === ws.name || !name.trim() || update.isPending}>
                Save
              </Button>
            )}
          </form>
          {!canManage && <p className="mt-3 text-xs text-muted-foreground">Only owners can change workspace settings.</p>}
        </CardContent>
      </Card>

      {canManage && !ws.is_personal && (
        <Card className="border-destructive/30">
          <CardHeader>
            <CardTitle>Delete workspace</CardTitle>
            <CardDescription>Deletes every project, environment and variable in it. The audit trail of the deletion is kept.</CardDescription>
            <CardAction>
            <Button variant="destructive" onClick={() => setConfirm(true)}>
              <Trash2 /> Delete
            </Button>
            </CardAction>
          </CardHeader>
        </Card>
      )}

      <AlertDialog open={confirm} onOpenChange={(o) => { setConfirm(o); setConfirmText(""); }}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete {ws.name}?</AlertDialogTitle>
            <AlertDialogDescription>
              Type <span className="font-mono text-foreground">{ws.slug}</span> to confirm. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <Input value={confirmText} onChange={(e) => setConfirmText(e.target.value)} className="font-mono" aria-label="Workspace slug" autoFocus />
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <Button
              variant="destructive"
              disabled={confirmText !== ws.slug || del.isPending}
              onClick={async () => {
                try {
                  await del.mutateAsync();
                  toast.success(`${ws.name} deleted`);
                  router.push("/dashboard");
                } catch (e) {
                  toast.error(errorMessage(e));
                }
              }}
            >
              Delete workspace
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}

function MembersTab({ ws }: { ws: Workspace }) {
  const router = useRouter();
  const members = useMembers(ws.id);
  const me = useMe();
  const add = useAddMember(ws.id);
  const updateRole = useUpdateMember(ws.id);
  const remove = useRemoveMember(ws.id);
  const [login, setLogin] = useState("");
  const [role, setRole] = useState<Role>("developer");
  const canManage = can(ws, "members:manage") && !ws.is_personal;
  const addErr = add.error instanceof ApiError ? add.error.fields.login : undefined;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Members</CardTitle>
        <CardDescription>
          {ws.is_personal
            ? "Personal workspaces have a single member. Create a team workspace to collaborate."
            : "Owners manage people and settings; developers configure and deploy; viewers have read-only access."}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-5">
        {canManage && (
          <form
            className="grid gap-3 rounded-lg border p-4 sm:grid-cols-[1fr_10rem_auto] sm:items-end"
            onSubmit={async (e) => {
              e.preventDefault();
              try {
                const m = await add.mutateAsync({ login: login.trim(), role });
                toast.success(`${m.login} added as ${m.role}`);
                setLogin("");
              } catch (err) {
                if (!(err instanceof ApiError && err.fields.login)) toast.error(errorMessage(err));
              }
            }}
          >
            <div className="space-y-1.5">
              <Label htmlFor="member-login">GitHub login</Label>
              <Input id="member-login" value={login} onChange={(e) => setLogin(e.target.value)} placeholder="octocat" aria-invalid={!!addErr} />
            </div>
            <div className="space-y-1.5">
              <Label>Role</Label>
              <Select value={role} onValueChange={(r) => setRole(r as Role)}>
                <SelectTrigger className="w-full capitalize"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {ROLES.map((r) => <SelectItem key={r} value={r} className="capitalize">{r}</SelectItem>)}
                </SelectContent>
              </Select>
            </div>
            <Button type="submit" disabled={!login.trim() || add.isPending}>
              <UserPlus /> Add member
            </Button>
            <div className="sm:col-span-3">
              {addErr ? <FieldError message={`Login: ${addErr}`} /> : <p className="text-xs text-muted-foreground">The person must have signed in to Aether once.</p>}
            </div>
          </form>
        )}

        {members.isLoading && <Skeleton className="h-24" />}
        {members.error && <ErrorState error={members.error} onRetry={() => members.refetch()} />}
        {members.data?.length === 0 && <EmptyState icon={Users} title="No members" />}
        {!!members.data?.length && (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Member</TableHead>
                  <TableHead>Role</TableHead>
                  <TableHead>Joined</TableHead>
                  {canManage && <TableHead className="w-16" />}
                </TableRow>
              </TableHeader>
              <TableBody>
                {members.data.map((m) => (
                  <TableRow key={m.user_id}>
                    <TableCell>
                      <div className="flex items-center gap-2.5">
                        <Avatar className="size-7">
                          {m.avatar_url && <AvatarImage src={m.avatar_url} alt="" />}
                          <AvatarFallback className="text-xs uppercase">{m.login.replace("dev:", "").slice(0, 2)}</AvatarFallback>
                        </Avatar>
                        <div>
                          <div className="text-sm font-medium">{m.name || m.login}{m.user_id === me.data?.id && <span className="ml-2 text-xs text-muted-foreground">(you)</span>}</div>
                          <div className="text-xs text-muted-foreground">{m.login}</div>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell>
                      {canManage ? (
                        <Select
                          value={m.role}
                          onValueChange={async (r) => {
                            try {
                              await updateRole.mutateAsync({ userId: m.user_id, role: r as Role });
                              toast.success(`${m.login} is now ${r}`);
                            } catch (e) {
                              toast.error(errorMessage(e));
                            }
                          }}
                        >
                          <SelectTrigger size="sm" className="w-32 capitalize"><SelectValue /></SelectTrigger>
                          <SelectContent>
                            {ROLES.map((r) => <SelectItem key={r} value={r} className="capitalize">{r}</SelectItem>)}
                          </SelectContent>
                        </Select>
                      ) : (
                        <RoleBadge role={m.role} />
                      )}
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">{formatRelative(m.joined_at)}</TableCell>
                    {canManage && (
                      <TableCell>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={`Remove ${m.login}`}
                          disabled={remove.isPending}
                          onClick={async () => {
                            try {
                              await remove.mutateAsync(m.user_id);
                              toast.success(`${m.login} removed`);
                              if (m.user_id === me.data?.id) router.push("/dashboard");
                            } catch (e) {
                              toast.error(errorMessage(e));
                            }
                          }}
                        >
                          <Trash2 />
                        </Button>
                      </TableCell>
                    )}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function AuditTab({ ws }: { ws: Workspace }) {
  const audit = useAudit(ws.id, true);
  const events = audit.data?.pages.flatMap((p) => p.events) ?? [];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Audit log</CardTitle>
        <CardDescription>Every change in this workspace, who made it, and the request it came from. Secret values are never recorded.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {audit.isLoading && <Skeleton className="h-40" />}
        {audit.error && <ErrorState error={audit.error} onRetry={() => audit.refetch()} />}
        {audit.data && events.length === 0 && <EmptyState icon={ScrollText} title="No events yet" />}
        {events.length > 0 && (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>When</TableHead>
                  <TableHead>Actor</TableHead>
                  <TableHead>Action</TableHead>
                  <TableHead>Details</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {events.map((e) => (
                  <TableRow key={e.id}>
                    <TableCell className="text-xs whitespace-nowrap text-muted-foreground" title={formatDateTime(e.created_at)}>{formatRelative(e.created_at)}</TableCell>
                    <TableCell className="text-sm">{e.actor_login ?? "deleted user"}</TableCell>
                    <TableCell><span className="rounded bg-muted px-1.5 py-0.5 font-mono text-xs">{e.action}</span></TableCell>
                    <TableCell className="max-w-md truncate font-mono text-xs text-muted-foreground">
                      {Object.entries(e.metadata).map(([k, v]) => `${k}=${String(v)}`).join("  ")}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
        {audit.hasNextPage && (
          <Button variant="outline" onClick={() => audit.fetchNextPage()} disabled={audit.isFetchingNextPage}>
            {audit.isFetchingNextPage ? "Loading…" : "Load older events"}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}
