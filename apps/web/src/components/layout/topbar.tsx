import { ChevronRight, Menu, LogOut, Shield, PanelLeftClose, PanelLeftOpen } from "lucide-react";
import { useActionAuth, useAuthQuery } from "@/features/auth/use.auth";
import { roleDisplayName } from "@/features/auth/auth-display";
import { brand } from "@/lib/brand";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useCurrentPageTitle } from "@/components/providers/page-title";
import { NotificationBell } from "@/features/me/notification/components/notification-bell";
import { UserAvatar } from "./user-avatar";
import { AccountMenuItems } from "./account-menu-items";
import { EnvironmentBadge } from "./environment-badge";
import { NavigationProgress } from "@/components/route-pending";

interface TopbarProps {
    onMenuClick?: () => void;
    onToggleSidebar?: () => void;
    sidebarCollapsed?: boolean;
}

export function Topbar({ onMenuClick, onToggleSidebar, sidebarCollapsed = false }: TopbarProps) {
    const { user } = useAuthQuery();
    const { logout } = useActionAuth();
    const title = useCurrentPageTitle();

    const initials = user
        ? `${user.profile.first_name[0]}${user.profile.last_name ? user.profile.last_name[0] : ""}`.toUpperCase()
        : "??";

    return (
        <header className="relative flex h-14 shrink-0 items-center justify-between gap-3 border-b border-border bg-background/80 px-4 backdrop-blur-sm md:px-6">
            <div className="flex min-w-0 items-center gap-2">
                <button
                    type="button"
                    onClick={onMenuClick}
                    className="grid size-9 shrink-0 place-items-center rounded-md border border-border text-muted-foreground transition-colors hover:border-primary/40 hover:text-foreground lg:hidden"
                    aria-label="Buka menu navigasi"
                >
                    <Menu className="size-4.5" />
                </button>

                {onToggleSidebar && (
                    <button
                        type="button"
                        onClick={onToggleSidebar}
                        className="hidden size-9 shrink-0 place-items-center rounded-md border border-border text-muted-foreground transition-colors hover:border-primary/40 hover:text-foreground lg:grid"
                        aria-label={sidebarCollapsed ? "Perluas sidebar" : "Ciutkan sidebar"}
                        title={sidebarCollapsed ? "Perluas sidebar (⌘B / Ctrl+B)" : "Ciutkan sidebar (⌘B / Ctrl+B)"}
                    >
                        {sidebarCollapsed ? (
                            <PanelLeftOpen className="size-4.5" />
                        ) : (
                            <PanelLeftClose className="size-4.5" />
                        )}
                    </button>
                )}

                <nav className="flex min-w-0 items-center gap-1.5 text-sm" aria-label="Breadcrumb">
                    <span className="hidden text-muted-foreground sm:inline">{brand.name}</span>
                    <ChevronRight className="hidden size-3.5 text-muted-foreground/50 sm:inline" />
                    <span className="truncate font-semibold tracking-tight text-foreground">{title}</span>
                </nav>
            </div>

            <div className="flex shrink-0 items-center gap-2">
                <EnvironmentBadge />
                <NotificationBell />
                <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                        <button
                            type="button"
                            className="grid size-8 cursor-pointer place-items-center rounded-full bg-secondary text-xs font-bold text-primary ring-1 ring-primary/30 transition-shadow hover:ring-primary/60"
                            aria-label="Akun"
                        >
                            <UserAvatar initials={initials} className="size-8" fallbackClassName="bg-transparent" />
                        </button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end" className="w-52">
                        <DropdownMenuLabel className="font-normal">
                            <div className="flex flex-col space-y-1">
                                <p className="text-sm font-semibold leading-none">
                                    {user?.profile.first_name} {user?.profile.last_name}
                                </p>
                                <p className="text-xs leading-none text-muted-foreground">
                                    {user?.email}
                                </p>
                                <div className="mt-1 flex items-center gap-1">
                                    <Shield className="size-3 text-primary/80" />
                                    <span className="text-[10px] font-bold uppercase tracking-wider text-primary/80">
                                        {roleDisplayName(user)}
                                    </span>
                                </div>
                            </div>
                        </DropdownMenuLabel>
                        <DropdownMenuSeparator />
                        <AccountMenuItems />
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                            variant="destructive"
                            onClick={() => logout.mutate()}
                            disabled={logout.isPending}
                        >
                            <LogOut />
                            <span>{logout.isPending ? "Keluar..." : "Keluar Sistem"}</span>
                        </DropdownMenuItem>
                    </DropdownMenuContent>
                </DropdownMenu>
            </div>
            <NavigationProgress />
        </header>
    );
}
