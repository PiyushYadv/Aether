"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { FieldError } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ApiError, errorMessage } from "@/lib/api";
import { useCreateWorkspace } from "@/lib/queries";

export function CreateWorkspaceDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const router = useRouter();
  const create = useCreateWorkspace();
  const [name, setName] = useState("");
  const fieldErr = create.error instanceof ApiError ? create.error.fields.name : undefined;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const ws = await create.mutateAsync(name);
      toast.success(`Created ${ws.name}`);
      onOpenChange(false);
      setName("");
      router.push(`/w/${ws.id}`);
    } catch (err) {
      if (!(err instanceof ApiError && err.fields.name)) toast.error(errorMessage(err));
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="space-y-4">
          <DialogHeader>
            <DialogTitle>Create a team workspace</DialogTitle>
            <DialogDescription>Invite teammates and share projects. You become its owner.</DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="ws-name">Name</Label>
            <Input id="ws-name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Acme Platform" maxLength={64} autoFocus aria-invalid={!!fieldErr} />
            <FieldError message={fieldErr} />
          </div>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={!name.trim() || create.isPending}>
              {create.isPending ? "Creating…" : "Create workspace"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
