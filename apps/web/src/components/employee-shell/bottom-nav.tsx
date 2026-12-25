import { Link, useRouterState, type LinkProps } from "@tanstack/react-router";
import { CalendarDays, ClipboardList, Fingerprint, House, Megaphone, UserRound, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";
import { currentNavPath } from "./bottom-nav.logic";

export interface EmployeeNavItem {
    label: string;
    /** A typed route path: a link to a route that does not exist fails the type check (L400). */
    to: LinkProps["to"];
    icon: LucideIcon;
}

/**
 * The bottom navigation lists only routes that exist (ADR 0039 §2, N11). Each pipeline adds its own entry with its own
 * route: `Pengumuman` (`/me/announcements`) came with `announcement` (ADR 0039 §2). The privacy notice is an item under `Akun`.
 */
export const EMPLOYEE_NAV_ITEMS: readonly EmployeeNavItem[] = [
    { label: "Beranda", to: "/me/home", icon: House },
    { label: "Jadwal", to: "/me/schedule", icon: CalendarDays },
    { label: "Absensi", to: "/me/attendance", icon: Fingerprint },
    { label: "Permohonan", to: "/me/permohonan", icon: ClipboardList },
    { label: "Pengumuman", to: "/me/announcements", icon: Megaphone },
    { label: "Akun", to: "/me", icon: UserRound },
];

interface EmployeeBottomNavProps {
    items?: readonly EmployeeNavItem[];
}

export function EmployeeBottomNav({ items = EMPLOYEE_NAV_ITEMS }: EmployeeBottomNavProps) {
    const pathname = useRouterState({ select: (state) => state.location.pathname });
    const current = currentNavPath(pathname, items.map((item) => String(item.to)));
    return (
        <nav aria-label="Navigasi utama" className="shrink-0 border-t border-border bg-background pb-[env(safe-area-inset-bottom)]">
            <ul className="flex items-stretch px-1">
                {items.map(({ label, to, icon: Icon }) => {
                    const active = to === current;
                    return (
                        // The width follows the label, so five labels fit at 360 px. Large text cuts a label and never overlaps the next one.
                        <li key={label} className="min-w-0 flex-auto">
                            <Link
                                to={to}
                                // `exact` stops the prefix match of the router; the current item comes from `currentNavPath`.
                                activeOptions={{ exact: true }}
                                aria-current={active ? "page" : undefined}
                                className={cn(
                                    "flex min-h-16 flex-col items-center justify-center gap-1 px-1 text-xs font-medium transition-colors",
                                    "hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
                                    active ? "font-semibold text-primary" : "text-muted-foreground",
                                )}
                            >
                                <span className={cn("flex h-7 w-full max-w-12 items-center justify-center rounded-full", active && "bg-primary/10")}>
                                    <Icon className="size-5 shrink-0" aria-hidden="true" />
                                </span>
                                <span className="max-w-full truncate">{label}</span>
                            </Link>
                        </li>
                    );
                })}
            </ul>
        </nav>
    );
}
