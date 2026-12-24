import { useEffect, type ReactNode } from "react";
import { useCurrentPageTitle } from "@/components/providers/page-title";
import { cn } from "@/lib/utils";
import { EmployeeBottomNav, type EmployeeNavItem } from "./bottom-nav";
import { EmployeeTopBar } from "./top-bar";

/** The scroll element of the shell. The router moves it to the top on a new page (`router.tsx`). */
export const EMPLOYEE_SCROLL_ID = "employee-scroll";

interface EmployeeShellProps {
    children: ReactNode;
    /** Bottom navigation entries. Default: the routes that exist (`EMPLOYEE_NAV_ITEMS`). */
    navItems?: readonly EmployeeNavItem[];
    /** Bell slot of the page head. */
    bell?: ReactNode;
    /** Beranda: the head lies on the dark panel that starts the page (AC161). */
    overlayHead?: boolean;
    /** Banner slot under the page head, above every page. `privacy-notice` fills it (BR31). An empty slot takes no space. */
    banner?: ReactNode;
}

/**
 * The employee shell (ADR 0039, BR27): mobile-only. One column that scrolls a page head, a banner slot, and the
 * page above a fixed bottom navigation. On a wide screen the same column stays centered at a maximum width. ADR 0039 §1 sets this width limit for
 * the shell, so DS-L01 (no max width on page content) does not apply here.
 */
export function EmployeeShell({ children, navItems, bell, banner, overlayHead = false }: EmployeeShellProps) {
    const title = useCurrentPageTitle();
    // A dialog renders in `body`, outside the column. The mark gives it the controls of the employee app (`styles.css`).
    useEffect(() => {
        document.body.dataset.shell = "employee";
        return () => {
            delete document.body.dataset.shell;
        };
    }, []);
    return (
        <div className="flex h-dvh w-full justify-center overflow-hidden bg-muted/40">
            <div
                data-testid="employee-column"
                data-shell="employee"
                className="flex h-full w-full max-w-md min-w-0 flex-col overflow-hidden border-x border-border bg-background"
            >
                {/* The padding stays on this element: the sticky action bars of the pages count on it (`-bottom-4`). */}
                <div
                    id={EMPLOYEE_SCROLL_ID}
                    data-testid="employee-scroll"
                    className={cn("relative flex min-h-0 flex-1 flex-col overflow-auto px-4 pb-4", !overlayHead && "pt-3")}
                >
                    <EmployeeTopBar title={title} bell={bell} overlay={overlayHead} />
                    {banner ? (
                        <div
                            data-testid="employee-banner-slot"
                            className={cn(
                                "shrink-0 empty:hidden",
                                // On the dark panel the banner gets the white of a card, and it starts below the bell.
                                overlayHead ? "attendance-surface -mx-4 bg-hero px-4 pt-16 [&>*]:bg-card" : "mb-4",
                            )}
                        >
                            {banner}
                        </div>
                    ) : null}
                    <main className="shrink-0 grow">{children}</main>
                </div>
                <EmployeeBottomNav items={navItems} />
            </div>
        </div>
    );
}
