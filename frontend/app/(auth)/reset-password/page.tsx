"use client";

import Link from "next/link";
import { Suspense, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { PasswordHint } from "@/components/password-hint";
import { PasswordInput } from "@/components/password-input";
import { apiFetch } from "@/lib/api";

type PageStatus = "checking" | "invalid" | "ready" | "done";

function ResetPasswordForm() {
  const searchParams = useSearchParams();
  const token = (searchParams.get("token") ?? "").trim();

  const [status, setStatus] = useState<PageStatus>(token === "" ? "invalid" : "checking");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // Check link validity right on page load so users don't type a password on an expired link
  useEffect(() => {
    if (token === "") {
      setStatus("invalid");
      return;
    }

    const controller = new AbortController();
    setStatus("checking");

    async function validate() {
      try {
        const res = await apiFetch(
          "/api/auth/reset-password/validate?token=" + encodeURIComponent(token),
          { signal: controller.signal }
        );
        setStatus(res.ok ? "ready" : "invalid");
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") return;
        setStatus("invalid");
      }
    }
    validate();

    return () => controller.abort();
  }, [token]);

  async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (busy) return;

    setError("");
    if (newPassword !== confirmPassword) {
      setError("Passwords do not match.");
      return;
    }

    setBusy(true);
    try {
      const res = await apiFetch("/api/auth/reset-password", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ token, new_password: newPassword }),
      });

      if (res.ok) {
        setStatus("done");
        return;
      }

      const data = await res.json().catch(() => ({}));
      setError(data.error || data.message || "Could not reset password.");
    } catch {
      setError("Could not reach the server.");
    } finally {
      setBusy(false);
    }
  }

  // 1. Checking token validity
  if (status === "checking") {
    return (
      <Card className="w-full max-w-sm">
        <CardHeader>
          <Skeleton className="h-7 w-44" />
          <Skeleton className="h-4 w-64" />
        </CardHeader>
        <CardContent className="space-y-3">
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </CardContent>
      </Card>
    );
  }

  // 2. Missing, invalid, used, or expired token
  if (status === "invalid") {
    return (
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle className="text-2xl">Link expired or invalid</CardTitle>
          <CardDescription>
            This password reset link is invalid, has expired, or has already been used.
          </CardDescription>
        </CardHeader>
        <CardFooter className="flex flex-col gap-3">
          <Link
            href="/forgot-password"
            className="inline-flex h-9 w-full items-center justify-center rounded-lg bg-primary px-3 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/80"
          >
            Request a new reset link
          </Link>
          <Link href="/login" className="text-sm text-muted-foreground hover:text-foreground hover:underline">
            Back to login
          </Link>
        </CardFooter>
      </Card>
    );
  }

  // 3. Password reset complete
  if (status === "done") {
    return (
      <Card className="w-full max-w-sm">
        <CardHeader>
          <CardTitle className="text-2xl">Password updated</CardTitle>
          <CardDescription>
            Your password has been reset. You can now log in with your new password.
          </CardDescription>
        </CardHeader>
        <CardFooter>
          <Link
            href="/login"
            className="inline-flex h-9 w-full items-center justify-center rounded-lg bg-primary px-3 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/80"
          >
            Go to login
          </Link>
        </CardFooter>
      </Card>
    );
  }

  // 4. Valid token -> choose a new password
  return (
    <Card className="w-full max-w-sm">
      <CardHeader>
        <CardTitle className="text-2xl">Reset password</CardTitle>
        <CardDescription>Choose a strong new password for your HomeFix account.</CardDescription>
      </CardHeader>

      <form onSubmit={handleSubmit}>
        <CardContent className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="new-password">New password</Label>
            <PasswordInput
              id="new-password"
              minLength={15}
              maxLength={128}
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
            <PasswordHint password={newPassword} />
          </div>

          <div className="space-y-2">
            <Label htmlFor="confirm-password">Confirm new password</Label>
            <PasswordInput
              id="confirm-password"
              minLength={15}
              maxLength={128}
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          </div>

          {error && (
            <p className="rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive">
              {error}
            </p>
          )}
        </CardContent>

        <CardFooter className="mt-6 flex flex-col gap-3">
          <Button
            type="submit"
            className="w-full"
            disabled={busy || newPassword === "" || confirmPassword === ""}
          >
            {busy ? "Resetting..." : "Reset password"}
          </Button>
          <Link href="/login" className="text-sm text-muted-foreground hover:text-foreground hover:underline">
            Back to login
          </Link>
        </CardFooter>
      </form>
    </Card>
  );
}

// Next.js App Router requires useSearchParams() to sit inside a Suspense boundary during build.
export default function ResetPasswordPage() {
  return (
    <Suspense
      fallback={
        <Card className="w-full max-w-sm">
          <CardHeader>
            <Skeleton className="h-7 w-44" />
            <Skeleton className="h-4 w-64" />
          </CardHeader>
          <CardContent className="space-y-3">
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
          </CardContent>
        </Card>
      }
    >
      <ResetPasswordForm />
    </Suspense>
  );
}
