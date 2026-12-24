import { useId, useMemo, useRef } from "react";
import { useRouter } from "@tanstack/react-router";
import { AlertTriangle, ChevronRight, CircleCheck, Clock, Megaphone } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoadMoreSentinel } from "@/components/ui/table/use-load-more-sentinel";
import type { ResponseOwnAnnouncementItemDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { dueDateLabel, ownAnnouncementPath, publishedLabel } from "../announcement.format";
import { useOwnAnnouncementFeed } from "../use.announcement";

interface AnnouncementRowProps {
    row: ResponseOwnAnnouncementItemDTO;
    onOpen: (id: string) => void;
}

function AnnouncementRow({ row, onOpen }: AnnouncementRowProps) {
    return (
        <li>
            <Button
                type="button"
                variant="ghost"
                data-testid="own-announcement-row"
                data-pending={row.pending}
                onClick={() => onOpen(row.id)}
                className="h-auto min-h-14 w-full justify-start gap-3 rounded-none p-4 text-left text-sm font-normal whitespace-normal focus-visible:ring-inset"
            >
                {/* Large text moves the title below the icon, so the title keeps the full width. */}
                <span className="flex min-w-0 flex-1 flex-wrap gap-3">
                    {row.pending && (
                        <span className="flex size-10 shrink-0 items-center justify-center self-start rounded-md bg-muted text-primary">
                            <Megaphone className="size-5" aria-hidden="true" />
                        </span>
                    )}
                    <span className="flex min-w-0 flex-[1_1_10rem] flex-col gap-1">
                        <span className={cn("break-words", row.pending ? "font-semibold" : "font-medium")}>{row.title}</span>
                        <span className="text-muted-foreground">Diterbitkan {publishedLabel(row.published_at)}</span>
                        {row.due_date !== null && (
                            <span
                                className={cn(
                                    "flex flex-wrap items-center gap-x-1.5 gap-y-1",
                                    row.overdue ? "text-destructive" : row.pending ? "text-warning" : "text-muted-foreground",
                                    row.pending && "font-medium",
                                )}
                            >
                                <Clock aria-hidden="true" />
                                <span>Tenggat {dueDateLabel(row.due_date)}</span>
                                {row.overdue && <Badge variant="destructive" className="max-w-full whitespace-normal">Lewat Tenggat</Badge>}
                            </span>
                        )}
                        {row.acknowledged_at !== null && (
                            <span className="flex items-center gap-1.5 font-medium text-success">
                                <CircleCheck aria-hidden="true" />
                                <span>Sudah Dikonfirmasi</span>
                            </span>
                        )}
                        {row.status === "EXPIRED" && (
                            <Badge variant="outline" className="self-start">
                                Berakhir
                            </Badge>
                        )}
                    </span>
                </span>
                <ChevronRight className="text-muted-foreground" aria-hidden="true" />
            </Button>
        </li>
    );
}

interface AnnouncementGroupProps {
    title: string;
    rows: ResponseOwnAnnouncementItemDTO[];
    count?: string;
    onOpen: (id: string) => void;
}

function AnnouncementGroup({ title, rows, count, onOpen }: AnnouncementGroupProps) {
    const titleId = useId();
    if (rows.length === 0) return null;
    return (
        <section aria-labelledby={titleId} className="flex flex-col gap-2.5">
            <div className="flex items-center justify-between gap-2">
                <h2 id={titleId} className="text-base font-semibold tracking-tight">
                    {title}
                </h2>
                {count !== undefined && (
                    <Badge variant="default" className="tabular-nums" data-testid="own-announcement-pending-count">
                        {count}
                    </Badge>
                )}
            </div>
            <ul className="flex flex-col divide-y divide-border overflow-hidden rounded-md bg-card shadow-card">
                {rows.map((row) => (
                    <AnnouncementRow key={row.id} row={row} onOpen={onOpen} />
                ))}
            </ul>
        </section>
    );
}

/**
 * `/me/announcements` of the employee shell (announcement ui.md → My announcements, AC37, AC50, AC57): the pending rows,
 * then the rest, infinite scroll with an opaque cursor. The opaque cursor stays in the query state, not in the URL.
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
            <div data-testid="own-announcement-skeleton" className="attendance-surface flex flex-col gap-3">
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

    // The API sends the pending rows first (BR20). While only pending rows are loaded, more of them can follow.
    const pending = rows.filter((row) => row.pending);
    const others = rows.filter((row) => !row.pending);
    const pendingCount = `${pending.length}${hasNextPage && others.length === 0 ? "+" : ""}`;

    return (
        <div className="attendance-surface flex flex-col gap-5">
            <AnnouncementGroup title="Perlu Konfirmasi" rows={pending} count={pendingCount} onOpen={open} />
            <AnnouncementGroup title="Lainnya" rows={others} onOpen={open} />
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
