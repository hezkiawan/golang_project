"use client";

import { useEffect, useRef, useState } from "react";
import { Check, Copy } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { apiFetch } from "@/lib/api";

type MfaSetupPanelProps = {
    onComplete: () => void;
    onCancel?: () => void;
    cancelLabel?: string;
};

export function MfaSetupPanel({
    onComplete,
    onCancel,
    cancelLabel = "Cancel",
}: MfaSetupPanelProps) {
    // Set up MFA only states
    const [qrDataURL, setQrDataURL] = useState("");
    const [secret, setSecret] = useState("");
    const [loadingSetup, setLoadingSetup] = useState(true);
    const [copied, setCopied] = useState(false);
    const setupFetchedRef = useRef(false);

    // Shared OTP form state
    const [code, setCode] = useState("");
    const [error, setError] = useState("");
    const [busy, setBusy] = useState(false);

    useEffect(() => {
        // TODO 1: Guard against React 19 Strict Mode double-mount using setupFetchedRef.
        if (setupFetchedRef.current) {
            return
        }
        setupFetchedRef.current = true

        async function fetchSetup() {
            try {
                // Call POST /api/auth/mfa/setup via apiFetch (no body needed — uses jwt cookie).
                const res = await apiFetch("/api/auth/mfa/setup", {
                    method: "POST",
                    headers: {
                        "Content-Type": "application/json",
                    }
                });

                // On res.ok: parse JSON, setQrDataURL(data.qr_data_url), setSecret(data.secret), return.
                if (res.ok) {
                    const data = await res.json();
                    setQrDataURL(data.qr_data_url);
                    setSecret(data.secret)
                    return
                }

                // On error / catch: setError(...)
                const data = await res.json().catch(() => ({}));
                setError(data.error || "Failed to generate MFA setup.");
            } catch {
                setError("Could not reach the server.");
            } finally {
                // Always setLoadingSetup(false)
                setLoadingSetup(false);
            }
        }

        fetchSetup()
    }, []);

    // to copy MFA setup secret to user's clipboard
    async function handleCopySecret() {
        try {
            // copies value to user's clipboard
            await navigator.clipboard.writeText(secret);

            setCopied(true);

            setTimeout(() => {
                setCopied(false);
            }, 2000);
        } catch {
            setError("Failed to copy setup key.");
        }
    }

    async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
        e.preventDefault();
        if (busy) return;

        setBusy(true);
        setError("");

        // On error / catch: setError(...) and setCode(""). Always setBusy(false) in finally.
        try {
            // POST /api/auth/mfa/confirm-setup with JSON body { code: code.trim() }.
            const res = await apiFetch("/api/auth/mfa/confirm-setup", {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                body: JSON.stringify({
                    code: code.trim()
                })
            });

            // On res.ok: call onComplete() and return.
            if (res.ok) {
                onComplete();
                return;
            }

            // kalau res not OK
            const data = await res.json().catch(() => ({}));
            setError(data.error || "Invalid or expired verification code.");
            setCode("");
        } catch {
            setError("Could not reach the server.");
            setCode("");
        } finally {
            setBusy(false);
        }
    }

    return (
        <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-3 rounded-lg border bg-muted/40 p-4">
                {loadingSetup ? (
                    <p className="py-8 text-center text-sm text-muted-foreground">
                        Generating QR code...
                    </p>
                ) : qrDataURL ? (
                    <>
                        <div className="flex justify-center">
                            <img
                                src={qrDataURL}
                                alt="Authenticator QR code"
                                className="size-48 rounded-lg border bg-white p-2"
                            />
                        </div>
                        <div className="space-y-1">
                            <p className="text-xs text-muted-foreground">
                                Can&apos;t scan the QR code? Enter this setup key manually:
                            </p>
                            <div className="flex items-center gap-2">
                                <code className="flex-1 truncate rounded border bg-background px-2.5 py-1.5 font-mono text-xs">
                                    {secret}
                                </code>
                                <Button type="button" variant="outline" size="sm" onClick={handleCopySecret}>
                                    {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
                                    {copied ? "Copied" : "Copy"}
                                </Button>
                            </div>
                        </div>
                    </>
                ) : null}
            </div>

            <div className="space-y-2">
                <Label htmlFor="mfa-setup-code">6-digit verification code</Label>
                <Input
                    id="mfa-setup-code"
                    type="text"
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    placeholder="123456"
                    maxLength={6}
                    value={code}
                    onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
                    className="text-center font-mono text-lg tracking-[0.35em]"
                    required
                />
            </div>

            {error && (
                <p className="rounded-md border border-destructive/50 bg-destructive/10 p-3 text-sm text-destructive">
                    {error}
                </p>
            )}

            <div className="flex flex-col gap-2">
                <Button
                    type="submit"
                    className="w-full"
                    disabled={busy || loadingSetup || !qrDataURL || code.trim().length !== 6}
                >
                    {busy ? "Verifying..." : "Verify & Enable MFA"}
                </Button>
                {onCancel && (
                    <Button type="button" variant="ghost" size="sm" className="w-full" onClick={onCancel}>
                        {cancelLabel}
                    </Button>
                )}
            </div>
        </form>
    );
}