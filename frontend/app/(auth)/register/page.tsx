"use client";

import Link from "next/link";
import { useState } from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { apiFetch } from "@/lib/api";
import { PasswordHint } from "@/components/password-hint";
import { PasswordInput } from "@/components/password-input";
import { ShieldCheck } from "lucide-react";
import { MfaSetupPanel } from "@/components/mfa-setup-panel";


export default function RegisterPage() {
    const router = useRouter();
    const [email, setEmail] = useState("");
    const [username, setUsername] = useState("");
    const [password, setPassword] = useState("");
    const [message, setMessage] = useState("");
    const [busy, setBusy] = useState(false);
    const [step, setStep] = useState<"form" | "mfa-choice" | "mfa-setup">("form");


    async function handleSubmit(e: React.FormEvent<HTMLFormElement>) {

        e.preventDefault();

        if (busy) return;

        setBusy(true)
        setMessage("");

        try {
            const res = await apiFetch("/api/auth/register", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ email: email, username: username, password: password }),
            });


            if (res.ok) {
                setStep("mfa-choice");
                return;
            }

            const data = await res.json().catch(() => ({}));
            setMessage(data.error || data.message || "register failed");
        } catch {
            setMessage("Could not reach the server");
        } finally {
            setBusy(false)
        }
    }

    if (step === "mfa-choice") {
        return (
            <Card className="w-full max-w-md">
                <CardHeader>
                    <div className="mb-1 flex items-center gap-2 text-primary">
                        <ShieldCheck className="size-5" />
                        <span className="text-xs font-medium uppercase tracking-wide">Account Created</span>
                    </div>
                    <CardTitle className="text-2xl">Protect your account with 2FA?</CardTitle>
                    <CardDescription>
                        Add an authenticator app now for extra security, or skip and enable it anytime in Profile Settings.
                    </CardDescription>
                </CardHeader>
                <CardFooter className="flex flex-col gap-2">
                    <Button type="button" className="w-full" onClick={() => setStep("mfa-setup")}>
                        Set up Authenticator App
                    </Button>
                    <Button type="button" variant="ghost" className="w-full" onClick={() => router.push("/")}>
                        Skip for now
                    </Button>
                </CardFooter>
            </Card>
        );
    }

    if (step === "mfa-setup") {
        return (
            <Card className="w-full max-w-md">
                <CardHeader>
                    <div className="mb-1 flex items-center gap-2 text-primary">
                        <ShieldCheck className="size-5" />
                        <span className="text-xs font-medium uppercase tracking-wide">Two-Factor Authentication</span>
                    </div>
                    <CardTitle className="text-2xl">Set up Authenticator App</CardTitle>
                    <CardDescription>
                        Scan this QR code with Google Authenticator or Microsoft Authenticator, then enter the 6-digit code.
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    {/*Render <MfaSetupPanel> with onComplete & onCancel both pushing to "/" and cancelLabel="Skip for now" */}
                    <MfaSetupPanel
                        onComplete={() => router.push("/")}
                        onCancel={() => router.push("/")}
                        cancelLabel="Skip for now"
                    />
                </CardContent>
            </Card>
        );
    }

    return (
        <Card className="w-full max-w-sm">
            <CardHeader>
                <CardTitle className="text-2xl">Create an account</CardTitle>
                <CardDescription>Register to start booking home services.</CardDescription>
            </CardHeader>

            <form onSubmit={handleSubmit}>
                <CardContent className="space-y-4">
                    <div className="space-y-2">
                        <Label htmlFor="email">Email</Label>
                        <Input id="email" type="email" value={email} onChange={(e) => setEmail(e.target.value)} />
                    </div>
                    <div className="space-y-2">
                        <Label htmlFor="username">Username</Label>
                        <Input id="username" value={username} onChange={(e) => setUsername(e.target.value)} />
                    </div>
                    <div className="space-y-2">
                        <Label htmlFor="password">Password</Label>
                        <PasswordInput id="password" minLength={15} maxLength={128} value={password} onChange={(e) => setPassword(e.target.value)} />
                        <PasswordHint password={password} userInputs={[username, email]} />
                    </div>
                    {message && <p className="text-sm text-destructive">{message}</p>}
                </CardContent>

                <CardFooter className="mt-6 flex flex-col gap-3">
                    <Button type="submit" className="w-full" disabled={busy || email.trim() === "" || username.trim() === "" || password === ""}>
                        {busy ? "Creating account..." : "Register"}
                    </Button>
                    <p className="text-sm text-muted-foreground">
                        Already have an account?{" "}
                        <Link href="/login" className="font-medium text-foreground">
                            Login
                        </Link>
                    </p>
                </CardFooter>
            </form>
        </Card>
    );
}