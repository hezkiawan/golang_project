"use client";

import Link from "next/link";
import { useState } from "react";
import { usePathname } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Menu, Wrench } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { RowsSkeleton } from "@/components/loading-skeletons";
import { useSession } from "@/lib/use-session";
import NotificationBell from "@/components/notification-bell";
import ThemeToggle from "@/components/theme-toggle";
import { UserAvatar } from "@/components/user-avatar";
import { Badge } from "@/components/ui/badge";

const links = [
    { href: "/admin/services", label: "Services" },
    { href: "/admin/users", label: "Users" },
    { href: "/admin/bookings", label: "Bookings" },
];

export default function AdminLayout({ children }: { children: React.ReactNode }) {
    const pathname = usePathname();
    // session check (asks the backend who is logged in) + logout, shared with the main layout
    const { me, loggingOut, logout } = useSession("admin");
    const [open, setOpen] = useState(false);

    // active page: a filled pill; other links: muted, with a light pill on hover
    function linkClass(href: string) {
        return pathname === href
            ? "rounded-md bg-muted px-3 py-1.5 text-sm font-medium text-foreground"
            : "rounded-md px-3 py-1.5 text-sm text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground";
    }

    function drawerLinkClass(href: string) {
        return pathname === href
            ? "rounded-md bg-muted px-3 py-3 text-base font-medium text-foreground"
            : "rounded-md px-3 py-3 text-base text-muted-foreground hover:bg-muted hover:text-foreground";
    }

    function handleLogout() {
        setOpen(false); // close the mobile drawer
        logout();
    }


    if (me === null) {
        return (
            <div>
                <header className="sticky top-0 z-40 border-b bg-background">
                    <div className="mx-auto flex max-w-5xl items-center justify-between px-4 py-4 sm:px-6">
                        <Skeleton className="h-6 w-24" />           {/* title sekeleton*/}
                        <div className="flex items-center gap-2 md:gap-4">
                            <ThemeToggle />
                            <NotificationBell />
                        </div>
                    </div>
                </header>
                <main className="mx-auto max-w-5xl space-y-4 px-4 py-6 sm:px-6 sm:py-8">
                    <Skeleton className="h-8 w-48" />              {/* page title */}
                    <RowsSkeleton />                                {/* page content */}
                </main>
            </div>
        )
    }

    return (
        <div>
            <header className="sticky top-0 z-40 border-b bg-card shadow-sm">
                <nav className="mx-auto flex max-w-5xl items-center justify-between px-4 py-4 sm:px-6">
                    {/* left side*/}
                    <div className="flex items-center gap-6">
                        <Link href="/" className="flex items-center gap-2 text-lg font-semibold tracking-tight">
                            {/* brand mark: the one solid blue element in the header */}
                            <span className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
                                <Wrench className="size-4" />
                            </span>
                            HomeFix
                        </Link>

                        <Badge variant="secondary">Admin</Badge>

                        {/* medium size links */}
                        <div className="hidden items-center gap-6 md:flex">
                            {links.map((l) => (
                                <Link key={l.href} href={l.href} className={linkClass(l.href)}>
                                    {l.label}
                                </Link>
                            ))}
                        </div>
                    </div>

                    {/* right side: the bell is visible at every width */}
                    <div className="flex items-center gap-2 md:gap-4">
                        <ThemeToggle />
                        <NotificationBell />
                        {/* medium size right size right side */}
                        <div className="hidden items-center gap-4 md:flex">
                            <Link href="/admin/profile" className="flex items-center gap-2 text-sm text-muted-foreground transition-colors hover:text-foreground">
                                <UserAvatar username={me.username} avatarUrl={me.avatar_url} size="sm" />
                                <span>Hi, {me.username}</span>
                            </Link>
                            <Button variant="outline" size="sm" onClick={handleLogout} disabled={loggingOut}>
                                {loggingOut ? "Logging out…" : "Logout"}
                            </Button>
                        </div>
                        {/* phone size hamburger button */}
                        <Button variant="ghost" size="icon" className="md:hidden" onClick={(e) => setOpen(true)}>
                            <Menu />
                        </Button>
                    </div>
                </nav>
            </header>

            <Sheet open={open} onOpenChange={setOpen}>
                <SheetContent side="right">
                    {/* Header */}
                    <SheetHeader>
                        <SheetTitle>Menu</SheetTitle>
                    </SheetHeader>

                    {/* links at the top, as full-width rows */}
                    <div className="flex flex-1 flex-col justify-center gap-1 px-2">
                        {links.map((l) => (
                            <Link key={l.href} href={l.href} className={drawerLinkClass(l.href)} onClick={() => setOpen(false)}>
                                {l.label}
                            </Link>
                        ))}
                    </div>

                    {/* footer */}
                    <SheetFooter className="border-t">
                        <Link
                            href="/admin/profile"
                            onClick={() => setOpen(false)}
                            className="flex items-center gap-2.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
                        >
                            <UserAvatar username={me.username} avatarUrl={me.avatar_url} size="sm" />
                            <span>Signed in as {me.username}</span>
                        </Link>
                        <Button variant="outline" className="w-full" onClick={handleLogout} disabled={loggingOut}>
                            {loggingOut ? "Logging out…" : "Logout"}
                        </Button>
                    </SheetFooter>
                </SheetContent>
            </Sheet>

            <main className="mx-auto max-w-5xl px-4 py-6 sm:px-6 sm:py-8">{children}</main>
        </div >
    );
}