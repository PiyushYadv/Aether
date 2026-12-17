"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";

import { FieldError } from "@/components/app/states";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api";
import { useDevLogin, useProviders } from "@/lib/queries";

export const signInErrors: Record<string, string> = {
  github_denied: "GitHub sign-in was cancelled.",
  state_mismatch: "That sign-in link didn't start in this browser. Please try again.",
  state_expired: "The sign-in attempt expired. Please try again.",
  exchange_failed: "GitHub rejected the sign-in code. Please try again.",
  profile_failed: "Couldn't read your GitHub profile. Please try again.",
  server_error: "Something went wrong on our side while signing you in.",
};

function GitHubIcon() {
  return (
    <svg viewBox="0 0 16 16" aria-hidden className="size-4" fill="currentColor">
      <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
    </svg>
  );
}

export function LoginCard() {
  const params = useSearchParams();
  const router = useRouter();
  const next = params.get("next") ?? "/dashboard";
  const errorCode = params.get("error");
  const providers = useProviders();
  const devLogin = useDevLogin();
  const [login, setLogin] = useState("");

  const githubHref = `/api/v1/auth/github/login?next=${encodeURIComponent(next)}`;
  const devFieldError = devLogin.error instanceof ApiError ? devLogin.error.fields.login : undefined;

  const submitDev = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await devLogin.mutateAsync(login.trim().toLowerCase());
      router.replace(next.startsWith("/") && !next.startsWith("//") ? next : "/dashboard");
    } catch {
      // Rendered below from devLogin.error.
    }
  };

  return (
    <Card>
      <CardHeader className="text-center">
        <CardTitle className="text-xl">Sign in to Aether</CardTitle>
        <CardDescription>Use your GitHub account. Aether only sees repositories you grant it.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {errorCode && (
          <Alert variant="destructive">
            <AlertDescription>{signInErrors[errorCode] ?? "Sign-in failed. Please try again."}</AlertDescription>
          </Alert>
        )}

        {providers.isLoading && <Skeleton className="h-9 w-full" />}
        {providers.isError && (
          <Alert variant="destructive">
            <AlertDescription>{errorMessage(providers.error)}</AlertDescription>
          </Alert>
        )}

        {providers.data && (
          <>
            {providers.data.github ? (
              <Button className="w-full" size="lg" asChild>
                <a href={githubHref}>
                  <GitHubIcon /> Continue with GitHub
                </a>
              </Button>
            ) : (
              <div className="space-y-2">
                <Button className="w-full" size="lg" disabled>
                  <GitHubIcon /> Continue with GitHub
                </Button>
                <p className="text-center text-xs text-muted-foreground">
                  GitHub sign-in isn&apos;t configured on this server. Set <code className="font-mono">GITHUB_CLIENT_ID</code> and{" "}
                  <code className="font-mono">GITHUB_CLIENT_SECRET</code> to enable it.
                </p>
              </div>
            )}

            {providers.data.dev_login && (
              <form onSubmit={submitDev} className="space-y-3">
                <div className="flex items-center gap-3 text-xs text-muted-foreground">
                  <Separator className="flex-1" /> local development <Separator className="flex-1" />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="dev-login">Development login</Label>
                  <Input
                    id="dev-login"
                    value={login}
                    onChange={(e) => setLogin(e.target.value)}
                    placeholder="alice"
                    autoComplete="off"
                    aria-invalid={!!devFieldError}
                  />
                  <FieldError message={devFieldError} />
                  {devLogin.isError && !devFieldError && <FieldError message={errorMessage(devLogin.error)} />}
                </div>
                <Button type="submit" variant="outline" className="w-full" disabled={!login.trim() || devLogin.isPending}>
                  {devLogin.isPending ? "Signing in…" : "Sign in without GitHub"}
                </Button>
                <p className="text-xs text-muted-foreground">Enabled only when the API runs with AETHER_ENV=development and AUTH_DEV_LOGIN=true.</p>
              </form>
            )}
          </>
        )}
      </CardContent>
    </Card>
  );
}
