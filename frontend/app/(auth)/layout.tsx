import ThemeToggle from "@/components/theme-toggle";

// login and register: no navbar, the page content is centered.
// The slim header puts the theme toggle where it is on every other page.
export default function AuthLayout({ children }: { children: React.ReactNode }) {
    return (
        <main className="relative flex min-h-screen items-center justify-center bg-muted p-4">
            <header className="absolute inset-x-0 top-0 flex items-center justify-between px-4 py-4 sm:px-6">
                <span className="text-lg font-semibold">HomeFix</span>
                <ThemeToggle />
            </header>
            {children}
        </main>
    );
}