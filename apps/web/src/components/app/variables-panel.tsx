"use client";

import { KeyRound, Lock, Pencil, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { EmptyState, ErrorState, FieldError } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, errorMessage } from "@/lib/api";
import { formatRelative } from "@/lib/format";
import { useDeleteVariable, usePutVariable, useVariables } from "@/lib/queries";
import type { EnvironmentName, Variable } from "@/lib/types";

/** Shows a variable's value; secrets are write-only and never reach the browser. */
export function VariableValue({ variable }: { variable: Variable }) {
  if (variable.is_secret) {
    return (
      <span className="inline-flex items-center gap-1.5 text-muted-foreground" title="Secret values are write-only">
        <Lock className="size-3.5" /> <span className="tracking-widest">••••••••</span>
      </span>
    );
  }
  return <span className="font-mono text-xs break-all">{variable.value}</span>;
}

export function VariablesPanel({ workspaceId, projectId, env, readOnly }: { workspaceId: string; projectId: string; env: EnvironmentName; readOnly: boolean }) {
  const vars = useVariables(workspaceId, projectId, env);
  const put = usePutVariable(workspaceId, projectId, env);
  const del = useDeleteVariable(workspaceId, projectId, env);
  const [key, setKey] = useState("");
  const [value, setValue] = useState("");
  const [secret, setSecret] = useState(false);
  const errors = put.error instanceof ApiError ? put.error.fields : {};

  const editExisting = (v: Variable) => {
    setKey(v.key);
    setSecret(v.is_secret);
    setValue(v.is_secret ? "" : (v.value ?? ""));
    put.reset();
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await put.mutateAsync({ key: key.trim(), value, is_secret: secret });
      toast.success(`${key.trim()} saved${secret ? " (encrypted, write-only)" : ""}`);
      setKey("");
      setValue("");
      setSecret(false);
    } catch (err) {
      if (!(err instanceof ApiError && Object.keys(err.fields).length)) toast.error(errorMessage(err));
    }
  };

  return (
    <div className="space-y-5">
      {!readOnly && (
        <form onSubmit={submit} className="grid gap-3 rounded-lg border p-4 sm:grid-cols-[1fr_2fr_auto_auto] sm:items-end">
          <div className="space-y-1.5">
            <Label htmlFor={`${env}-key`}>Key</Label>
            <Input id={`${env}-key`} value={key} onChange={(e) => setKey(e.target.value)} placeholder="DATABASE_URL" className="font-mono" aria-invalid={!!errors.key} />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor={`${env}-value`}>Value</Label>
            <Input
              id={`${env}-value`}
              value={value}
              type={secret ? "password" : "text"}
              autoComplete="off"
              onChange={(e) => setValue(e.target.value)}
              placeholder={secret ? "Stored encrypted; cannot be read back" : "value"}
              className="font-mono"
              aria-invalid={!!errors.value}
            />
          </div>
          <label className="flex h-8 items-center gap-2 text-sm">
            <Switch checked={secret} onCheckedChange={setSecret} aria-label="Secret" /> Secret
          </label>
          <Button type="submit" disabled={!key.trim() || put.isPending}>
            {put.isPending ? "Saving…" : "Save"}
          </Button>
          <div className="sm:col-span-4">
            <FieldError message={errors.key && `Key ${errors.key}`} />
            <FieldError message={errors.value && `Value ${errors.value}`} />
          </div>
        </form>
      )}

      {vars.isLoading && <Skeleton className="h-24" />}
      {vars.error && <ErrorState error={vars.error} onRetry={() => vars.refetch()} />}
      {vars.data?.length === 0 && (
        <EmptyState icon={KeyRound} title="No variables" className="py-10">
          Variables are injected into the container at deploy time. Mark credentials as secret: they are encrypted at rest and never shown again.
        </EmptyState>
      )}
      {!!vars.data?.length && (
        <div className="overflow-x-auto rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Key</TableHead>
                <TableHead>Value</TableHead>
                <TableHead>Updated</TableHead>
                {!readOnly && <TableHead className="w-24" />}
              </TableRow>
            </TableHeader>
            <TableBody>
              {vars.data.map((v) => (
                <TableRow key={v.key}>
                  <TableCell className="font-mono text-xs">{v.key}</TableCell>
                  <TableCell><VariableValue variable={v} /></TableCell>
                  <TableCell className="text-xs text-muted-foreground">{formatRelative(v.updated_at)}</TableCell>
                  {!readOnly && (
                    <TableCell className="text-right">
                      <Button variant="ghost" size="icon-sm" onClick={() => editExisting(v)} aria-label={`Edit ${v.key}`}>
                        <Pencil />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Delete ${v.key}`}
                        disabled={del.isPending}
                        onClick={async () => {
                          try {
                            await del.mutateAsync(v.key);
                            toast.success(`${v.key} deleted`);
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
    </div>
  );
}
