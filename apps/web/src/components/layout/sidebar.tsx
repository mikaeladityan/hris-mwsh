import { LogOut, Shield, ChevronsUpDown } from "lucide-react";
import { SidebarNav } from "./sidebar-nav";
import { AccountMenuItems } from "./account-menu-items";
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
import { cn } from "@/lib/utils";
import { UserAvatar } from "./user-avatar";
import { MenuSearchTrigger } from "./menu-search-trigger";

interface SidebarProps {
  onNavigate?: () => void;
  collapsed?: boolean;
  onSearch: (trigger: HTMLButtonElement) => void;
}

/**
 * Sidebar shell — brand, scrollable nav, user footer. Rendered as a fixed column
 * on desktop and inside a Sheet drawer on mobile (see the layout route). `onNavigate`
 * lets the mobile drawer close itself after a link is followed. `collapsed` collapses
 * the desktop rail to icon-only (toggled via the layout route, e.g. ⌘B / Ctrl+B).
 */
export function Sidebar({ onNavigate, collapsed = false, onSearch }: SidebarProps) {
  const { user } = useAuthQuery();
  const { logout } = useActionAuth();

  const initials = user
    ? `${user.profile.first_name[0]}${user.profile.last_name ? user.profile.last_name[0] : ""}`.toUpperCase()
    : "??";

  return (
    <div className="relative flex h-full w-full flex-col bg-sidebar text-sidebar-foreground">
      {/* Primary hairline on the inner edge (desktop only) */}
      <div className="pointer-events-none absolute inset-y-0 right-0 hidden w-px bg-gradient-to-b from-transparent via-primary/30 to-transparent lg:block" />

      {/* Brand */}
      <div className={cn("flex h-14 shrink-0 items-center gap-3 px-5", collapsed && "justify-center px-0")}>
        <img
          src="/favicon.svg"
          alt={collapsed ? brand.name : ""}
          width={32}
          height={32}
          className="size-8 shrink-0 rounded-md shadow-card"
        />
        {!collapsed && (
          <div className="flex flex-col leading-none">
            <span className="text-sm font-bold tracking-tight">
              {brand.name}
            </span>
            <span className="mt-0.5 text-[10px] font-medium uppercase tracking-[0.2em] text-sidebar-foreground/40">
              v1.0.0
            </span>
          </div>
        )}
      </div>

      <div className="mx-5 h-px accent-rule" />

      <div className="shrink-0 px-3 pt-3">
        <MenuSearchTrigger collapsed={collapsed} onOpen={onSearch} />
      </div>

      <SidebarNav onNavigate={onNavigate} collapsed={collapsed} />

      {/* User chip */}
      <div className="shrink-0 border-t border-sidebar-foreground/[0.06] p-3">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className={cn(
                "flex w-full items-center gap-3 rounded-md px-2 py-2 text-left transition-colors hover:bg-card/[0.04]",
                collapsed && "justify-center px-0",
              )}
            >
              <span className="grid size-9 shrink-0 place-items-center rounded-full bg-sidebar-accent/15 text-xs font-bold text-sidebar-accent ring-1 ring-sidebar-accent/30">
                <UserAvatar initials={initials} className="size-9" fallbackClassName="bg-transparent" />
              </span>
              {!collapsed && (
                <>
                  <span className="flex min-w-0 flex-1 flex-col leading-tight">
                    <span className="truncate text-[13px] font-semibold">
                      {user?.profile.first_name} {user?.profile.last_name}
                    </span>
                    <span className="truncate text-[11px] text-sidebar-foreground/45">
                      {roleDisplayName(user)}
                    </span>
                  </span>
                  <ChevronsUpDown className="size-3.5 text-sidebar-foreground/30" />
                </>
              )}
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side="right"
            align="end"
            className="w-64"
            sideOffset={12}
          >
            <DropdownMenuLabel className="font-normal">
              <div className="flex flex-col space-y-1">
                <p className="text-sm font-semibold leading-none">
                  {user?.profile.first_name} {user?.profile.last_name}
                </p>
                <p className="text-muted-foreground text-xs leading-none">
                  {user?.email}
                </p>
                <div className="mt-1 flex items-center gap-1">
                  <Shield className="size-3 text-sidebar-accent" />
                  <span className="text-[10px] font-bold uppercase tracking-wider text-sidebar-accent">
                    {roleDisplayName(user)}
                  </span>
                </div>
              </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <AccountMenuItems onNavigate={onNavigate} />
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
    </div>
  );
}
