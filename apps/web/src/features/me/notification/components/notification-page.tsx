import { useRouter } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { AlertTriangle, BellOff, ChevronRight } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { usePageTitle } from "@/components/providers/page-title";
import { isActAsAtom } from "@/features/auth/auth.store";
import type { ResponseNotificationDTO } from "@/lib/contract-types";
import { formatWib } from "@/lib/utils";
import { NOTIFICATION_PAGE_TAKE } from "../notification.queries";
import { isSafePushLink } from "../push-link";
import { useActionNotificationRead, useNotificationPage } from "../use.notification";

interface NotificationPageProps {
    page: number;
    onPageChange: (page: number) => void;
}

/**
 * `/me/notifications` of the employee shell (schedule ui.md → Pemberitahuan, BR35, AC72): the own notifications, newest first, paged 25.
 * A row marks itself read and follows its in-app link, for example `/me/schedule`. The look follows `docs/modules/attendance/DESIGN.md`.
 */
export function NotificationPage({ page, onPageChange }: NotificationPageProps) {
    usePageTitle("Pemberitahuan");
    const router = useRouter();
    const isActAs = useAtomValue(isActAsAtom);
    const { data, isLoading, isError, refetch } = useNotificationPage(page);
    const markRead = useActionNotificationRead();

    // Act-as never writes the target's read state (AC45). Only an in-app path is followed (FS04).
    const select = (row: ResponseNotificationDTO) => {
        if (row.read_at === null && !isActAs) markRead.mutate(row.slug);
        if (isSafePushLink(row.link)) router.history.push(row.link);
    };

    if (isLoading) {
        return (
            <div data-testid="notification-page-skeleton" className="attendance-surface flex flex-col gap-3">
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-24 w-full" />
                ))}
            </div>
        );
    }

    if (isError || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
                <p className="text-sm font-semibold">Pemberitahuan gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Coba lagi
                </Button>
            </div>
        );
    }

    if (data.items.length === 0 && page === 1) {
        return (
            <div className="flex flex-col items-center gap-2 py-10 text-center">
                <BellOff className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm text-muted-foreground">Belum ada pemberitahuan.</p>
            </div>
        );
    }

    const totalPages = Math.max(1, Math.ceil(data.total / NOTIFICATION_PAGE_TAKE));

    return (
        <div className="attendance-surface flex flex-col gap-4">
            <ul className="divide-y divide-border overflow-hidden rounded-md bg-card shadow-card">
                {data.items.map((row) => {
                    const unread = row.read_at === null;
                    return (
                        <li key={row.slug}>
                            <Button
                                type="button"
                                variant="ghost"
                                onClick={() => select(row)}
                                className="h-auto min-h-14 w-full justify-start gap-3 rounded-none p-4 text-left text-sm font-normal whitespace-normal focus-visible:ring-inset"
                            >
                                <span className="mt-1.5 flex size-2 shrink-0 self-start">
                                    {unread && <span aria-hidden="true" data-testid="notification-unread-dot" className="size-2 rounded-full bg-primary" />}
                                </span>
                                <span className="flex min-w-0 flex-1 flex-col gap-1 break-words">
                                    {unread && <span className="sr-only">Belum dibaca</span>}
                                    <span className={unread ? "font-semibold" : "font-medium text-muted-foreground"}>
                                        {row.title}
                                    </span>
                                    <span className={unread ? "text-foreground" : "text-muted-foreground"}>{row.message}</span>
                                    <span className="text-xs text-muted-foreground">{formatWib(row.created_at)}</span>
                                </span>
                                {isSafePushLink(row.link) && <ChevronRight className="text-muted-foreground" aria-hidden="true" />}
                            </Button>
                        </li>
                    );
                })}
            </ul>
            {totalPages > 1 && (
                <nav aria-label="Halaman pemberitahuan" className="flex flex-wrap items-center justify-between gap-3">
                    <Button variant="outline" size="sm" disabled={page <= 1} onClick={() => onPageChange(page - 1)}>
                        Sebelumnya
                    </Button>
                    <span className="text-xs text-muted-foreground">
                        Halaman {page} dari {totalPages}
                    </span>
                    <Button variant="outline" size="sm" disabled={page >= totalPages} onClick={() => onPageChange(page + 1)}>
                        Berikutnya
                    </Button>
                </nav>
            )}
        </div>
    );
}
