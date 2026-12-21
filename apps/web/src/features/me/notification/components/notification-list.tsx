import { useMemo, useRef } from "react";
import { AlertTriangle, BellOff } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { LoadMoreStatus } from "@/components/ui/table/load-more-status";
import { useLoadMoreSentinel } from "@/components/ui/table/use-load-more-sentinel";
import { cn, formatWib } from "@/lib/utils";
import type { ResponseNotificationDTO } from "@hris/shared/me/notification/notification.schema";
import { useNotificationList } from "../use.notification";

interface NotificationListProps {
    onSelect: (row: ResponseNotificationDTO) => void;
}

/** Popover body: loading, error, empty, and the infinite list (ui.md → Popover Notifikasi). */
export function NotificationList({ onSelect }: NotificationListProps) {
    const { data, isLoading, isError, refetch, hasNextPage, isFetchingNextPage, fetchNextPage } = useNotificationList();
    const scrollRef = useRef<HTMLDivElement>(null);
    const sentinelRef = useRef<HTMLDivElement>(null);
    const rows = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data]);
    const total = data?.pages[0]?.total ?? 0;

    useLoadMoreSentinel({
        sentinelRef,
        rootRef: scrollRef,
        enabled: hasNextPage && !isFetchingNextPage,
        loadedCount: rows.length,
        onLoadMore: () => void fetchNextPage(),
    });

    if (isLoading && rows.length === 0) {
        return (
            <div data-testid="notification-skeleton" className="space-y-3 p-3">
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-10 w-full" />
                ))}
            </div>
        );
    }

    if (isError && rows.length === 0) {
        return (
            <div className="flex flex-col items-center gap-3 px-4 py-8 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden />
                <p className="text-sm font-semibold">Notifikasi gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Coba lagi
                </Button>
            </div>
        );
    }

    if (rows.length === 0) {
        return (
            <div className="flex flex-col items-center gap-2 px-4 py-8 text-center">
                <BellOff className="size-6 text-muted-foreground" aria-hidden />
                <p className="text-sm text-muted-foreground">Belum ada notifikasi.</p>
            </div>
        );
    }

    return (
        <div ref={scrollRef} className="max-h-96 overflow-y-auto">
            <ul className="divide-y divide-border">
                {rows.map((row) => {
                    const unread = row.read_at === null;
                    return (
                        <li key={row.slug}>
                            <Button
                                type="button"
                                variant="ghost"
                                onClick={() => onSelect(row)}
                                className="h-auto w-full items-start justify-start gap-2 whitespace-normal rounded-none px-3 py-2.5 text-left"
                            >
                                <span className="mt-1.5 flex size-2 shrink-0">
                                    {unread && (
                                        <span
                                            data-testid="notification-unread-dot"
                                            aria-hidden="true"
                                            className="size-2 rounded-full bg-primary"
                                        />
                                    )}
                                </span>
                                <span className="flex min-w-0 flex-col gap-0.5">
                                    {unread && <span className="sr-only">Belum dibaca</span>}
                                    <span className={cn("text-sm", unread ? "font-medium text-foreground" : "font-normal text-muted-foreground")}>
                                        {row.title}
                                    </span>
                                    <span className="text-xs font-normal text-muted-foreground">{row.message}</span>
                                    <span className="text-xs font-normal text-muted-foreground">{formatWib(row.created_at)}</span>
                                </span>
                            </Button>
                        </li>
                    );
                })}
            </ul>
            <LoadMoreStatus
                loaded={rows.length}
                total={total}
                hasNextPage={hasNextPage}
                isFetchingNextPage={isFetchingNextPage}
                onLoadMore={() => void fetchNextPage()}
                sentinelRef={sentinelRef}
            />
        </div>
    );
}
