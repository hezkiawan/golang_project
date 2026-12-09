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

export default function RegisterPage() {
    const router = useRouter();
    const [email, setEmail] = useState("");
    const [username, setUsername] = useState("");
    const [password, setPassword] = useState("");
    const [message, setMessage] = useState("");
    const [busy, setBusy] = useState(false);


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
                router.push("/login");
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