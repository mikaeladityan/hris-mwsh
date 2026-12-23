import type { ReactNode } from "react";
import { useCurrentPageTitle } from "@/components/providers/page-title";
import { EmployeeBottomNav, type EmployeeNavItem } from "./bottom-nav";
import { EmployeeTopBar } from "./top-bar";

interface EmployeeShellProps {
    children: ReactNode;
    /** Bottom navigation entries. Default: the routes that exist (`EMPLOYEE_NAV_ITEMS`). */
    navItems?: readonly EmployeeNavItem[];
    /** Bell slot of the top bar. */
    bell?: ReactNode;
    /** Banner slot under the top bar, above every page. `privacy-notice` fills it (BR31). An empty slot takes no space. */
    banner?: ReactNode;
}

/**
 * The employee shell (ADR 0039, BR27): mobile-only. One column with a top bar, a banner slot, the page, and a bottom
 * navigation. On a wide screen the same column stays centered at a maximum width. ADR 0039 §1 sets this width limit for
 * the shell, so DS-L01 (no max width on page content) does not apply here.
 */
export function EmployeeShell({ children, navItems, bell, banner }: EmployeeShellProps) {
    const title = useCurrentPageTitle();
    return (
        <div className="flex h-dvh w-full justify-center overflow-hidden bg-muted/40">
            <div
                data-testid="employee-column"
                className="flex h-full w-full max-w-md min-w-0 flex-col overflow-hidden border-x border-border bg-background"
            >
                <EmployeeTopBar title={title} bell={bell} />
                {banner ? (
                    <div data-testid="employee-banner-slot" className="shrink-0 border-b border-border px-4 py-3 empty:hidden">
                        {banner}
                    </div>
                ) : null}
                <main className="min-h-0 flex-1 overflow-auto p-4">{children}</main>
                <EmployeeBottomNav items={navItems} />
            </div>
        </div>
    );
}
