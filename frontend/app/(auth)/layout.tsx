import ThemeToggle from "@/components/theme-toggle";
import { Wrench } from "lucide-react";

// login and register: no navbar, the page content is centered.
// The slim header puts the theme toggle where it is on every other page.
export default function AuthLayout({ children }: { children: React.ReactNode }) {
    return (
        <main className="relative flex min-h-screen items-center justify-center bg-background p-4">
            <header className="absolute inset-x-0 top-0 flex items-center justify-between px-4 py-4 sm:px-6">
                <span className="flex items-center gap-2 text-lg font-semibold tracking-tight">
                    <span className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
                        <Wrench className="size-4" />
                    </span>
                    HomeFix
                </span>
                <ThemeToggle />
            </header>
            {children}
        </main>
    );
}