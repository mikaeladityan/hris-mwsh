import { useEffect, useMemo, useRef } from "react";
import { Link } from "@tanstack/react-router";
import { AlertTriangle, Clock } from "lucide-react";
import { PermohonanTabs } from "@/components/employee-shell/permohonan-tabs";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { useLoadMoreSentinel } from "@/components/ui/table/use-load-more-sentinel";
import { useDeadlineNow } from "@/hooks/use-deadline-now";
import type { OvertimeMyOrderRowDTO, OvertimeOwnChipDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { DAY_TYPE_LABELS, OWN_CHIP_FILTERS } from "../overtime.labels";
import { canRespondToOrder, formatWindowInZone } from "../overtime.format";
import { useMyOvertimeOrders } from "../use.overtime";
import { OvertimeStatusBadge } from "./overtime-status-badge";

/** An order that waits for the answer of the employee shows a warning chip in place of the plain status (DS-C08). */
function OrderCard({ row, now }: { row: OvertimeMyOrderRowDTO; now: Date }) {
    const waiting = canRespondToOrder(row, now);
    return (
        <li>
            <Link
                to="/me/permohonan/lembur/$id"
                params={{ id: row.id }}
                data-testid="overtime-card"
                className="flex items-start justify-between gap-3 rounded-md border border-border bg-background px-3 py-3 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
                <div className="flex min-w-0 flex-col gap-0.5">
                    <span className="text-sm font-medium">{formatWindowInZone(row.window_start, row.window_end, row.time_zone)}</span>
                    <span className="text-[10px] text-muted-foreground">
                        {row.reference} · {DAY_TYPE_LABELS[row.day_type]}
                    </span>
                </div>
                {waiting ? (
                    <StatusPill className="border-warning/40 bg-warning/10 text-warning">Perlu Diterima</StatusPill>
                ) : (
                    <OvertimeStatusBadge status={row.status} />
                )}
            </Link>
        </li>
    );
}

function ChipNav({ active }: { active: OvertimeOwnChipDTO | undefined }) {
    return (
        <nav aria-label="Filter perintah" className="flex flex-wrap gap-2">
            {OWN_CHIP_FILTERS.map(({ value, label }) => (
                <Link
                    key={label}
                    to="/me/permohonan/lembur"
                    search={value ? { chip: value } : {}}
                    replace
                    aria-current={value === active ? "true" : undefined}
                    className={cn(
                        "rounded-full border px-3 py-1 text-xs font-medium transition-colors",
                        value === active ? "border-primary bg-primary text-primary-foreground" : "border-border text-muted-foreground hover:text-foreground",
                    )}
                >
                    {label}
                </Link>
            ))}
        </nav>
    );
}

/**
 * `/me/permohonan/lembur`, tab `Lembur`: list report in its phone form (overtime ui.md → Own orders). Infinite scroll by
 * keyset cursor, no virtualization, at most 100 rows loaded. The employee creates no order, so the tab has no primary action.
 */
export function OvertimeMeList({ chip }: { chip: OvertimeOwnChipDTO | undefined }) {
    usePageTitle("Permohonan");
    const { data, isLoading, isError, isFetchNextPageError, refetch, hasNextPage, isFetchingNextPage, fetchNextPage } = useMyOvertimeOrders(chip ? { chip } : {});
    const sentinelRef = useRef<HTMLDivElement>(null);
    const rows = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data]);
    // `Perlu Diterima` ends at `window_start`, and `Aktif` ends at `window_end` of an `ACTIVE` order. The clock renews the cards at
    // each instant, and the list reads again so that the filter drops the orders that left it (DS-C08, tofe-r2-r2-s4-F2).
    const now = useDeadlineNow(rows.flatMap((row) => (row.status === "ACTIVE" ? [row.window_start, row.window_end] : [row.window_start])));
    const firstClock = useRef(true);
    useEffect(() => {
        if (firstClock.current) {
            firstClock.current = false;
            return;
        }
        void refetch();
        // Only a tick of the clock reads the list again.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [now]);

    useLoadMoreSentinel({
        sentinelRef,
        // A failed next fetch stops the auto-load; "Muat Lagi" retries.
        enabled: hasNextPage && !isFetchingNextPage && !isFetchNextPageError,
        loadedCount: rows.length,
        onLoadMore: () => void fetchNextPage(),
    });

    let body;
    if (isLoading) {
        body = (
            <div data-testid="overtime-skeleton" className="flex flex-col gap-2">
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-16 w-full" />
                ))}
            </div>
        );
    } else if (isError && rows.length === 0) {
        body = (
            <Alert variant="destructive">
                <AlertTriangle aria-hidden="true" />
                <AlertTitle>Perintah lembur tidak dapat dimuat. Coba lagi.</AlertTitle>
                <AlertDescription>
                    <Button variant="outline" size="sm" onClick={() => void refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    } else if (rows.length === 0) {
        body = (
            <div className="flex flex-col items-center gap-3 py-8 text-center">
                <Clock className="size-6 text-muted-foreground" aria-hidden="true" />
                {chip ? (
                    <>
                        <p className="text-sm text-muted-foreground">Tidak ada perintah untuk filter ini</p>
                        <Button asChild variant="outline" size="sm">
                            <Link to="/me/permohonan/lembur" search={{}} replace>
                                Reset Filter
                            </Link>
                        </Button>
                    </>
                ) : (
                    <p className="text-sm text-muted-foreground">Belum ada perintah lembur</p>
                )}
            </div>
        );
    } else {
        body = (
            <>
                <ul className="flex flex-col gap-2">
                    {rows.map((row) => (
                        <OrderCard key={row.id} row={row} now={now} />
                    ))}
                </ul>
                <div ref={sentinelRef} aria-hidden="true" className="h-px w-full" />
                <p aria-live="polite" className="text-center text-xs text-muted-foreground">
                    {rows.length} perintah dimuat
                </p>
                {isFetchNextPageError ? (
                    // The loaded cards stay; only the next page failed (overtime ui.md → States).
                    <Alert variant="destructive">
                        <AlertTriangle aria-hidden="true" />
                        <AlertTitle>Perintah berikutnya gagal dimuat.</AlertTitle>
                        <AlertDescription>
                            <Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={() => void fetchNextPage()}>
                                Coba Lagi
                            </Button>
                        </AlertDescription>
                    </Alert>
                ) : (
                    hasNextPage && (
                        <Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={() => void fetchNextPage()} className="self-center">
                            {isFetchingNextPage ? "Memuat..." : "Muat Lagi"}
                        </Button>
                    )
                )}
            </>
        );
    }

    return (
        <div className="flex w-full flex-col gap-4">
            <PermohonanTabs />
            <ChipNav active={chip} />
            {body}
        </div>
    );
}
