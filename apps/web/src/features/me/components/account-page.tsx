import type { ReactNode } from "react";
import { usePageTitle } from "@/components/providers/page-title";
import { cn } from "@/lib/utils";

/** The look of the employee screens for the shared cards: white, a soft shadow, and no border (`docs/modules/attendance/DESIGN.md`). */
export const employeeCards = "attendance-surface [&_[data-slot=card]]:border-0 [&_[data-slot=card]]:shadow-card";

/**
 * A page below Akun in the employee shell (schedule BR65). It shows the cards of `/account` in one column.
 */
export function AccountPage({ title, className, children }: { title: string; className?: string; children: ReactNode }) {
    usePageTitle(title);
    return (
        <div className={cn("flex w-full flex-col gap-5", employeeCards, className)}>{children}</div>
    );
}
