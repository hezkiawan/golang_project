"use client";

import Link from "next/link";
import { useState } from "react";
import { usePathname } from "next/navigation";
import { Menu, Wrench } from "lucide-react"
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { RowsSkeleton } from "@/components/loading-skeletons";
import { useSession } from "@/lib/use-session";
import NotificationBell from "@/components/notification-bell";
import ThemeToggle from "@/components/theme-toggle";
import { UserAvatar } from "@/components/user-avatar";

const links = [
  { href: "/", label: "Services" },
  { href: "/bookings", label: "Bookings" },
];

export default function MainLayout({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  // session check (asks the backend who is logged in) + logout, shared with the admin layout
  const { me, loggingOut, logout } = useSession("user");

  const [open, setOpen] = useState(false);

  function handleLogout() {
    setOpen(false); // close the mobile drawer
    logout();
  }

  // link berubah jadi medium font
  // active page: a filled pill; other links: muted, with a light pill on hover
  function linkClass(href: string) {
    return pathname === href
      ? "rounded-md bg-muted px-3 py-1.5 text-sm font-medium text-foreground"
      : "rounded-md px-3 py-1.5 text-sm text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground";
  }

  // drawer links: bigger text + padding so the whole row is easy to tap
  function drawerLinkClass(href: string) {
    return pathname === href
      ? "rounded-md bg-muted px-3 py-3 text-base font-medium text-foreground"
      : "rounded-md px-3 py-3 text-base text-muted-foreground hover:bg-muted hover:text-foreground";
  }

  // ga kasih liat page sampe log in
  if (me === null) {
    return (
      <div>
        <header className="sticky top-0 z-40 border-b bg-background">
          <div className="mx-auto flex max-w-5xl items-center justify-between px-4 py-4 sm:px-6">
            <Skeleton className="h-6 w-24" />           {/* title skeleton*/}
            <div className="flex items-center gap-2">
              <ThemeToggle />
              <Skeleton className="h-8 w-8 md:w-40" />    {/* navbar skeleton */}
            </div>
          </div>
        </header>
        <main className="mx-auto max-w-5xl space-y-4 px-4 py-6 sm:px-6 sm:py-8">
          <Skeleton className="h-8 w-48" />              {/* page title */}
          <RowsSkeleton />                                {/* page content */}
        </main>
      </div>
    );
  }

  return (
    <div>
      <header className="sticky top-0 z-40 border-b bg-card shadow-sm">
        <nav className="mx-auto flex max-w-5xl items-center justify-between px-4 py-4 sm:px-6">
          {/* left side*/}
          <div className="flex items-center gap-6">
            <Link href="/" className="flex items-center gap-2 text-lg font-semibold tracking-tight">
              {/* brand logo */}
              <span className="flex size-8 items-center justify-center rounded-lg bg-primary text-primary-foreground">
                <Wrench className="size-4" />
              </span>
              HomeFix
            </Link>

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
              <Link href="/profile" className="flex items-center gap-2 text-sm text-muted-foreground transition-colors hover:text-foreground">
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
              href="/profile"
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