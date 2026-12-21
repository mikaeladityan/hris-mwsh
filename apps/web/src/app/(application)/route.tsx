import { createFileRoute, Outlet, redirect } from "@tanstack/react-router";
import { useCallback, useEffect, useState } from "react";
import { Sidebar } from "@/components/layout/sidebar";
import { Topbar } from "@/components/layout/topbar";
import { MenuSearch } from "@/components/layout/menu-search";
import { SIDEBAR_COLLAPSED_KEY } from "@/components/layout/sidebar-storage";
import { Sheet, SheetContent, SheetTitle } from "@/components/ui/sheet";
import { ActAsBanner } from "@/features/me/act-as/components/act-as-banner";
import { decideShell } from "@/features/auth/auth.shell";
import { cn } from "@/lib/utils";
import { isEditableTarget } from "@/lib/keyboard";

export const Route = createFileRoute("/(application)")({
  // Shell terproteksi: gate + bootstrap token (refresh dari cookie) jalan di CLIENT saat hydration.
  // SSR di-skip karena cookie REFRESH-TOKEN (path /api/auth) tak ikut di request halaman → refresh server pasti gagal.
  ssr: false,
  beforeLoad: async ({ context, location }) => {
    // Token and /me bootstrap (see auth.shell.ts): the answers are bound to the session that asked.
    const decision = await decideShell(context.store, context.queryClient);
    // The last check runs in the same step as the redirect: a login that installed another session since the decision
    // must not be sent to the login page (a stale `inactive` notice would block a valid session).
    const outcome = decision.settle();
    if (outcome === "rate_limited") throw redirect({ to: "/login", search: { notice: "rate_limited" } });
    if (outcome === "account_changed") throw redirect({ to: "/login", search: { notice: "account_changed" } });
    if (outcome === "inactive") throw redirect({ to: "/login", search: { notice: "inactive" } });
    // location.href = pathname + search string (relatif); location.search adalah objek ter-parse.
    if (outcome === "login") throw redirect({ to: "/login", search: { next: location.href } });
  },
  component: AppLayout,
});

function AppLayout() {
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
