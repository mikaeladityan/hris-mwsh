import { createFileRoute, Outlet, redirect } from "@tanstack/react-router";
import { useCallback, useEffect, useState } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { Topbar } from "@/components/layout/topbar";
import { MenuSearch } from "@/components/layout/menu-search";
import { SIDEBAR_COLLAPSED_KEY } from "@/components/layout/sidebar-storage";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { ActAsBanner } from "@/features/me/act-as/components/act-as-banner";
import { AnomalyBadgeSync } from "@/features/attendance/components/anomalies/anomaly-badge-sync";
import { RosterBadgeSync } from "@/features/schedule/components/roster-badge-sync";
import { useHydrateAtoms } from "jotai/utils";
import { useAuthQuery } from "@/features/auth/use.auth";
import { resolveShell, shellRedirect, userDataHeaders } from "@/features/auth/auth.shell";
import type { AuthUser } from "@/features/auth/auth.schema";
import { currentUserAtom } from "@/features/auth/auth.store";
import { jotaiStore } from "@/lib/store";
import { cn } from "@/lib/utils";
import { isEditableTarget } from "@/lib/keyboard";

export const Route = createFileRoute("/(application)")({
  // Shell terproteksi, dirender di SERVER (ADR 0033 §9, BR16). Tanpa cookie sesi, guard ini melempar redirect
  // sebelum HTML shell dikirim (AC18). Guard hanya UX; setiap server function memeriksa sesinya sendiri (BR4).
  beforeLoad: async ({ context, location }): Promise<undefined> => {
    const outcome = await resolveShell(context.store, context.queryClient, location.pathname);
    // location.href = pathname + search string (relatif); location.search adalah objek ter-parse.
    if (outcome !== "ready") throw redirect(shellRedirect(outcome, location.href));
    return undefined;
  },
  // Halaman dengan data pengguna tidak boleh disimpan cache bersama (AC19).
  headers: userDataHeaders,
  component: AppLayout,
});

function AppLayout() {
    // The server render puts the user into the store of its own request (`resolveShell`). The browser store starts
    // empty after a page load, so it takes the same user from the query cache that the server dehydrated.
    const { user } = useAuthQuery();
    useHydrateAtoms(new Map<typeof currentUserAtom, AuthUser>(user ? [[currentUserAtom, user]] : []), { store: jotaiStore });

    const [mobileOpen, setMobileOpen] = useState(false);
    const [collapsed, setCollapsed] = useState<boolean>(() => {
        try {
            return window.localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === "1";
        } catch {
            return false;
        }
    });

    const toggleSidebar = useCallback(() => {
        setCollapsed((prev) => {
            const next = !prev;
            try {
                window.localStorage.setItem(SIDEBAR_COLLAPSED_KEY, next ? "1" : "0");
            } catch {
                /* storage unavailable — collapse still works for this session */
            }
            return next;
        });
    }, []);

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "b") return;
            if (isEditableTarget(event.target)) return;
            event.preventDefault();
            toggleSidebar();
        };
        window.addEventListener("keydown", onKeyDown);
        return () => window.removeEventListener("keydown", onKeyDown);
    }, [toggleSidebar]);

    return (
        <MenuSearch onNavigate={() => setMobileOpen(false)}>
            {onSearch => (
                <div className={cn(
                    "flex h-dvh w-full overflow-hidden bg-background [--application-sidebar-width:0px]",
                    collapsed ? "lg:[--application-sidebar-width:4rem]" : "lg:[--application-sidebar-width:16rem]",
                )}>
                    {/* Desktop sidebar — fixed column, collapsible to an icon rail (⌘B / Ctrl+B) */}
                    <aside
                        className={cn(
                            "hidden shrink-0 overflow-hidden transition-[width] duration-200 ease-in-out lg:block",
                            collapsed ? "w-16" : "w-64",
                        )}
                    >
                        <Sidebar collapsed={collapsed} onSearch={onSearch} />
                    </aside>

                    {/* Mobile sidebar — slide-over drawer */}
                    <Sheet open={mobileOpen} onOpenChange={setMobileOpen}>
                        <SheetContent
                            side="left"
                            aria-describedby={undefined}
                            className="w-72 border-0 bg-sidebar p-0"
                        >
                            <SheetTitle className="sr-only">Navigasi</SheetTitle>
                            <Sidebar onNavigate={() => setMobileOpen(false)} onSearch={onSearch} />
                        </SheetContent>
                    </Sheet>

                    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
                        <Topbar
                            onMenuClick={() => setMobileOpen(true)}
                            onToggleSidebar={toggleSidebar}
                            sidebarCollapsed={collapsed}
                        />
                        {/* Act-as banner: full width above every page, only during act-as */}
                        <ActAsBanner />
                        <RosterBadgeSync />
                        <AnomalyBadgeSync />
                        {/* Full-width main — no max-width container; pages own their layout */}
                        <main className="flex-1 overflow-auto p-4 md:p-6">
                            <Outlet />
                        </main>
                    </div>
                </div>
            )}
        </MenuSearch>
    );
}
