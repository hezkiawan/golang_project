"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Check, Copy, ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { apiFetch } from "@/lib/api";

const MFA_STORAGE_KEY = "homefix_mfa_challenge";

type MFAChallenge = {
    mode: "setup" | "verify";
    challengeToken: string;
};

export default function MFAPage() {
    const router = useRouter();
    // represents mode (verify or setup) and token
    const [challenge, setChallenge] = useState<MFAChallenge | null>(null);

    // Setup-only state (QR code & manual Base32 key)
    const [qrDataURL, setQrDataURL] = useState(""); // holds qr code
    const [secret, setSecret] = useState(""); // stores b32 totp secret - manual entry
    const [loadingSetup, setLoadingSetup] = useState(false);
    const [copied, setCopied] = useState(false); // controls 'copy' -> copied -> after a while back to copy
    const setupFetchedRef = useRef(false); // if true to block block if we have fetch the totp secret 

    // Shared OTP form state
    const [code, setCode] = useState("");
    const [error, setError] = useState("");
    const [busy, setBusy] = useState(false);

    // 1. get MFA_STORAGE_KEY from session storage, if missing redirect to login , if not setChallenge(parse)
    useEffect(() => {
        const raw = sessionStorage.getItem(MFA_STORAGE_KEY);

        if (!raw) {
            router.replace("/login");
            return;
        }

        try {
            const parsed = JSON.parse(raw);

            if (
                (parsed.mode !== "setup" && parsed.mode !== "verify") ||
                typeof parsed.challengeToken !== "string"
            ) {
                router.replace("/login");
                return;
            }

            setChallenge(parsed);
        } catch {
            router.replace("/login");
        }
    }, [router]);


    // 2. main flow for setup, runs when challenge changes
    useEffect(() => {
        if (challenge?.mode !== "setup") {
            return;
        }

        // React Strict Mode runs effects twice in development.
        // Only fetch the setup QR once.
        if (setupFetchedRef.current) {
            return;
        }
        const currentChallenge = challenge;
        setupFetchedRef.current = true;

        async function fetchSetup() {
            setLoadingSetup(true);
            setError("");

            try {
                // fetch endpoint that will return secret and qrdataurl
                const res = await apiFetch("/api/auth/mfa/setup", {
                    method: "POST",
                    headers: {
                        "Content-Type": "application/json",
                    },
                    body: JSON.stringify({
                        challenge_token: currentChallenge.challengeToken,
                    }),
                });

                // set states secret and qrdataurl
                if (res.ok) {
                    const data = await res.json();
                    setQrDataURL(data.qr_data_url);
                    setSecret(data.secret);
                    return;
                }

                const data = await res.json().catch(() => ({}));
                setError(data.error || "Failed to generate MFA setup.");
            } catch {
                setError("Could not reach the server.");
            } finally {
                setLoadingSetup(false);
            }
        }

        fetchSetup();
    }, [challenge]);

    // 3. function to paste secret to users keyboard
    async function handleCopySecret() {
        try {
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

        // kalaau challege null return , ga ada challenge token
        if (!challenge || busy) return;

        // tergantug setup apa verify beda endpoint
        const endpoint =
            challenge.mode === "setup"
                ? "/api/auth/mfa/confirm-setup"
                : "/api/auth/mfa/verify";

        setBusy(true);
        setError("");

        try {
            const res = await apiFetch(endpoint, {
                method: "POST",
                headers: {
                    "Content-Type": "application/json",
                },
                body: JSON.stringify({
                    challenge_token: challenge.challengeToken,
                    code: code.trim(),
                }),
            });

            // kalau aman push ke home sesuai role
            if (res.ok) {
                const data = await res.json();

                // remove challenge token di session storage
                sessionStorage.removeItem(MFA_STORAGE_KEY);

                router.push(data.role === "admin" ? "/admin/services" : "/");
                return;
            }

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

    function handleBackToLogin() {
        sessionStorage.removeItem(MFA_STORAGE_KEY);
        router.push("/login");
    }

    if (!challenge) {
        return null;
    }

    const isSetup = challenge.mode === "setup";

    return (
        <Card className="w-full max-w-md">
            <CardHeader>
                <div className="mb-1 flex items-center gap-2 text-primary">
                    <ShieldCheck className="size-5" />
                    <span className="text-xs font-medium uppercase tracking-wide">Two-Factor Authentication</span>
                </div>
                <CardTitle className="text-2xl">
                    {isSetup ? "Set up Authenticator App" : "Enter verification code"}
                </CardTitle>
                <CardDescription>
                    {isSetup
                        ? "Scan this QR code with Google Authenticator or Microsoft Authenticator, then enter the 6-digit code."
                        : "Open Google Authenticator or Microsoft Authenticator and enter the current 6-digit code for HomeFix."}
                </CardDescription>
            </CardHeader>

            <form onSubmit={handleSubmit}>
                <CardContent className="space-y-4">
                    {isSetup && (
                        <div className="space-y-3 rounded-lg border bg-muted/40 p-4">
                            {loadingSetup ? (
                                <p className="py-8 text-center text-sm text-muted-foreground">Generating QR code...</p>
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
                    )}

                    <div className="space-y-2">
                        <Label htmlFor="mfa-code">6-digit code</Label>
                        <Input
                            id="mfa-code"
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
                </CardContent>

                <CardFooter className="mt-6 flex flex-col gap-2">
                    <Button
                        type="submit"
                        className="w-full"
                        disabled={busy || loadingSetup || code.trim().length !== 6}
                    >
                        {busy ? "Verifying..." : isSetup ? "Verify & Enable MFA" : "Verify"}
                    </Button>
                    <Button type="button" variant="ghost" size="sm" className="w-full" onClick={handleBackToLogin}>
                        Back to login
                    </Button>
                </CardFooter>
            </form>
        </Card>
    );
}