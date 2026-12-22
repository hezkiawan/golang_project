"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { apiFetch } from "@/lib/api";

const MFA_STORAGE_KEY = "homefix_mfa_challenge";

type MFAChallenge = {
    challengeToken: string;
};

export default function MFAPage() {
    const router = useRouter();
    // represents mode (verify or setup) and token
    const [challenge, setChallenge] = useState<MFAChallenge | null>(null);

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
                parsed.mode !== "verify" ||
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


    async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
        e.preventDefault();

        // kalaau challege null return , ga ada challenge token
        if (!challenge || busy) return;

        setBusy(true);
        setError("");

        try {
            const res = await apiFetch("/api/auth/mfa/verify", {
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

    return (
        <Card className="w-full max-w-md">
            <CardHeader>
                <div className="mb-1 flex items-center gap-2 text-primary">
                    <ShieldCheck className="size-5" />
                    <span className="text-xs font-medium uppercase tracking-wide">Two-Factor Authentication</span>
                </div>
                <CardTitle className="text-2xl">
                    {"Enter verification code"}
                </CardTitle>
                <CardDescription>
                    {"Open your authenticator app and enter the current 6-digit code for HomeFix."}
                </CardDescription>
            </CardHeader>

            <form onSubmit={handleSubmit}>
                <CardContent className="space-y-4">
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
                        disabled={busy || code.trim().length !== 6}
                    >
                        {busy ? "Verifying..." : "Verify"}
                    </Button>
                    <Button type="button" variant="ghost" size="sm" className="w-full" onClick={handleBackToLogin}>
                        Back to login
                    </Button>
                </CardFooter>
            </form>
        </Card>
    );
}