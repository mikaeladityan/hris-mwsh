import type { MouseEvent } from "react";
import { Link, useCanGoBack, useRouter, useRouterState, type LinkProps } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { ChevronLeft } from "lucide-react";
import { Button } from "@/components/ui/button";
import { currentUserAtom } from "@/features/auth/auth.store";
import { EMPLOYEE_NAV_ITEMS } from "./bottom-nav";
import { parentPath } from "./bottom-nav.logic";

const NAV_PATHS = EMPLOYEE_NAV_ITEMS.map((item) => String(item.to));

/**
 * The back link of the page head (AC161). It returns to the page before it, so a page that Beranda opened goes back to
 * Beranda. A page that opened first (a notification, a saved link) goes up to its menu item.
 */
export function EmployeeBackLink() {
    const router = useRouter();
    const canGoBack = useCanGoBack();
    const pathname = useRouterState({ select: (state) => state.location.pathname });
    // The guard sends an account with a default password back to this page, so a way out would do nothing (employee BR23).
    const locked = useAtomValue(currentUserAtom)?.must_change_password === true;
    const parent = parentPath(pathname, NAV_PATHS);
    if (parent === null || locked) return null;

    const goBack = (event: MouseEvent) => {
        if (!canGoBack || event.metaKey || event.ctrlKey || event.shiftKey) return;
        event.preventDefault();
        router.history.back();
    };

    return (
        <Button asChild variant="ghost" size="icon" className="-ml-3 size-11 shrink-0">
            {/* reason: `parentPath` returns only paths of `EMPLOYEE_NAV_ITEMS`, which are typed route paths. */}
            <Link to={parent as LinkProps["to"]} aria-label="Kembali" onClick={goBack}>
                <ChevronLeft className="size-6" aria-hidden="true" />
            </Link>
        </Button>
    );
}
