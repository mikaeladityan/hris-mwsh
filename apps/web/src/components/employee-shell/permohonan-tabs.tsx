import { Link, type LinkProps } from "@tanstack/react-router";
import { cn } from "@/lib/utils";

interface PermohonanTab {
    label: string;
    /** A typed route path: a link to a route that does not exist fails the type check (L400). */
    to: LinkProps["to"];
}

/**
 * The tabs of the bottom-nav item `Permohonan` (permohonan ui.md → Entry): `Pengajuan` and `Saldo Cuti`. Each pipeline adds
 * its tab with its route (N11): `Lembur` comes with the overtime screens, not before its route exists. The default tab is `Pengajuan`.
 */
export const PERMOHONAN_TABS: readonly PermohonanTab[] = [
    { label: "Pengajuan", to: "/me/permohonan" },
    { label: "Saldo Cuti", to: "/me/permohonan/saldo" },
];

export function PermohonanTabs() {
    return (
        <nav aria-label="Permohonan" className="flex border-b border-border">
            {PERMOHONAN_TABS.map(({ label, to }) => (
                <Link
                    key={label}
                    to={to}
                    activeOptions={{ exact: true }}
                    activeProps={{ "aria-current": "page", className: "border-primary text-primary" }}
                    inactiveProps={{ className: "border-transparent text-muted-foreground" }}
                    className={cn(
                        "-mb-px border-b-2 px-4 py-2 text-sm font-medium transition-colors",
                        "hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    )}
                >
                    {label}
                </Link>
            ))}
        </nav>
    );
}
