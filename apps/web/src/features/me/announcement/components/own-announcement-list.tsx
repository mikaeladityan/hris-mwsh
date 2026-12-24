import { useMemo, useRef } from "react";
import { useRouter } from "@tanstack/react-router";
import { AlertTriangle, Megaphone } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoadMoreSentinel } from "@/components/ui/table/use-load-more-sentinel";
import type { ResponseOwnAnnouncementItemDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { dueDateLabel, ownAnnouncementPath, publishedLabel } from "../announcement.format";
import { useOwnAnnouncementFeed } from "../use.announcement";

function AnnouncementRow({ row, onOpen }: { row: ResponseOwnAnnouncementItemDTO; onOpen: (id: string) => void }) {
    const acknowledged = row.acknowledged_at !== null;
    return (
        <li>
            <Button
                type="button"
                variant="ghost"
                data-testid="own-announcement-row"
                data-pending={row.pending}
                onClick={() => onOpen(row.id)}
                className="h-auto w-full flex-col items-stretch gap-1.5 whitespace-normal rounded-md border border-border bg-background px-3 py-3 text-left"
            >
                {/* The badge goes to a new line only when one word of the title does not fit beside it (large text). */}
                <span className="flex flex-wrap items-start justify-between gap-2">
                    <span className={cn("flex-1 text-sm", row.pending ? "font-semibold text-foreground" : "font-medium text-foreground")}>
                        {row.title}
                    </span>
                    {row.pending && <Badge variant="default">Perlu Konfirmasi</Badge>}
                    {acknowledged && <Badge variant="secondary">Sudah Dikonfirmasi</Badge>}
                </span>
                <span className="text-xs font-normal text-muted-foreground">Diterbitkan {publishedLabel(row.published_at)}</span>
                {(row.due_date !== null || row.status === "EXPIRED") && (
                    <span className="flex flex-wrap items-center gap-2 text-xs font-normal text-muted-foreground">
                        {row.due_date !== null && <span>Tenggat {dueDateLabel(row.due_date)}</span>}
                        {row.overdue && <Badge variant="destructive">Lewat Tenggat</Badge>}
                        {row.status === "EXPIRED" && <Badge variant="outline">Berakhir</Badge>}
                    </span>
                )}
            </Button>
        </li>
    );
}

/**
 * `/me/announcements` of the employee shell (announcement ui.md → My announcements, AC37, AC50): a card per row, pending
 * first, infinite scroll with an opaque cursor. The opaque cursor stays in the query state, not in the URL.
 */
export function OwnAnnouncementList() {
    usePageTitle("Pengumuman Saya");
    const router = useRouter();
    const { data, isLoading, isError, isFetchNextPageError, refetch, hasNextPage, isFetchingNextPage, fetchNextPage } =
        useOwnAnnouncementFeed();
    const sentinelRef = useRef<HTMLDivElement>(null);
    const rows = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data]);

    useLoadMoreSentinel({
        sentinelRef,
        // A failed next fetch stops the auto-load; "Muat lagi" retries with the same cursor.
        enabled: hasNextPage && !isFetchingNextPage && !isFetchNextPageError,
        loadedCount: rows.length,
        onLoadMore: () => void fetchNextPage(),
    });

    const open = (id: string) => router.history.push(ownAnnouncementPath(id));

    if (isLoading) {
        return (
            <div data-testid="own-announcement-skeleton" className="flex flex-col gap-3">
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-20 w-full" />
                ))}
            </div>
        );
    }

    if (isError && rows.length === 0) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
                <p className="text-sm font-semibold">Pengumuman gagal dimuat.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Muat lagi
                </Button>
            </div>
        );
    }

    if (rows.length === 0) {
        return (
            <div className="flex flex-col items-center gap-2 py-10 text-center">
                <Megaphone className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm text-muted-foreground">Belum ada pengumuman untuk Anda.</p>
            </div>
        );
    }

    return (
        <div className="flex flex-col gap-3">
            <ul className="flex flex-col gap-3">
                {rows.map((row) => (
                    <AnnouncementRow key={row.id} row={row} onOpen={open} />
                ))}
            </ul>
            <div ref={sentinelRef} aria-hidden="true" className="h-px w-full" />
            <p aria-live="polite" className="text-center text-xs text-muted-foreground">
                {rows.length} pengumuman dimuat
            </p>
            {hasNextPage && (
                <Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={() => void fetchNextPage()} className="self-center">
                    {isFetchingNextPage ? "Memuat..." : "Muat lagi"}
                </Button>
            )}
        </div>
    );
}
