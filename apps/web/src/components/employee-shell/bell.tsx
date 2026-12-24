import { Link } from "@tanstack/react-router";
import { Bell } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useNotificationCount } from "@/features/me/notification/use.notification";

const BADGE_MAX = 99;

/**
 * The bell in the page head of the employee shell (BR35, ADR 0039 §2). It shows the unread count and opens the shell page
 * `/me/notifications`, not a popover: the shell is one narrow column. Every signed-in account reads its own rows (the API scopes them).
 */
export function EmployeeBell() {
    const count = useNotificationCount();
    const unread = count.data?.unread_count ?? 0;
    const label = unread > 0 ? `Notifikasi, ${unread} belum dibaca` : "Notifikasi";

    return (
        <Button asChild variant="ghost" size="icon" className="relative size-11">
            <Link to="/me/notifications" search={{ page: 1 }} aria-label={label}>
                <Bell className="size-6" aria-hidden="true" />
                {unread > 0 && (
                    <span
                        data-testid="employee-bell-badge"
                        aria-hidden="true"
                        className="absolute top-0.5 right-0 grid min-w-4 place-items-center rounded-full bg-destructive px-1 text-[10px] font-bold leading-4 text-destructive-foreground"
                    >
                        {unread > BADGE_MAX ? `${BADGE_MAX}+` : unread}
                    </span>
                )}
            </Link>
        </Button>
    );
}
