import { Link, type LinkProps } from "@tanstack/react-router";
import { CalendarDays, ClipboardList, Fingerprint, Megaphone, UserRound, type LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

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
    return (
        <nav aria-label="Navigasi utama" className="shrink-0 border-t border-border bg-background pb-[env(safe-area-inset-bottom)]">
            <ul className="flex items-stretch">
                {items.map(({ label, to, icon: Icon }) => (
                    <li key={label} className="min-w-0 flex-1">
                        <Link
                            to={to}
                            activeProps={{ "aria-current": "page", className: "text-primary" }}
                            inactiveProps={{ className: "text-muted-foreground" }}
                            className={cn(
                                "flex h-14 flex-col items-center justify-center gap-0.5 text-xs font-medium transition-colors",
                                "hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
                            )}
                        >
                            <Icon className="size-5" aria-hidden="true" />
                            <span className="truncate">{label}</span>
                        </Link>
                    </li>
                ))}
            </ul>
        </nav>
    );
}
