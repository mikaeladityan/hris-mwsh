import { useMemo, useRef } from "react";
import { AlertTriangle, History } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoadMoreSentinel } from "@/components/ui/table/use-load-more-sentinel";
import type { LeaveLedgerEntryDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { entryDisplayUnits, formatHistoryDate, formatSignedDays } from "../leave.format";
import { BUCKET_LABELS, ENTRY_KIND_LABELS } from "../leave.labels";
import { useMyLeaveLedger } from "../use.leave";

function HistoryRow({ entry }: { entry: LeaveLedgerEntryDTO }) {
    const units = entryDisplayUnits(entry);
    // Text carries the sign, so colour is never the only signal (DS-A05).
    // The reference and the reason are two facts (leave ui.md → Own history): show both when they differ (AC24).
    const details = [entry.reference_label, entry.reason].filter((text, index, all): text is string => Boolean(text) && all.indexOf(text) === index);
    return (
        <li data-testid="leave-history-row" className="flex items-start justify-between gap-3 rounded-md border border-border bg-background px-3 py-3">
            <div className="flex min-w-0 flex-col gap-0.5">
                <span className="text-xs text-muted-foreground">{formatHistoryDate(entry.occurred_on)}</span>
                <span className="text-sm font-medium">
                    {ENTRY_KIND_LABELS[entry.kind]}
                    <span className="font-normal text-muted-foreground"> · {BUCKET_LABELS[entry.bucket]}</span>
                </span>
                {details.map((text) => (
                    <span key={text} className="break-words text-xs text-muted-foreground">
                        {text}
                    </span>
                ))}
            </div>
            <span className={cn("shrink-0 text-sm font-semibold tabular-nums", units < 0 ? "text-destructive" : "text-success")}>
                {formatSignedDays(units)}
            </span>
        </li>
    );
}

/**
 * The own history of `/me/permohonan/saldo`: infinite scroll with a keyset cursor, no virtualization, at most 100 rows
 * loaded (leave ui.md → List loading mode, AC24, AC26). The cursor stays in the query state, not in the URL.
 */
export function LeaveHistoryInfiniteScroll() {
    const { data, isLoading, isError, isFetchNextPageError, refetch, hasNextPage, isFetchingNextPage, fetchNextPage } = useMyLeaveLedger();
    const sentinelRef = useRef<HTMLDivElement>(null);
    const rows = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data]);

    useLoadMoreSentinel({
        sentinelRef,
        // A failed next fetch stops the auto-load; "Muat Lagi" retries with the same cursor.
        enabled: hasNextPage && !isFetchingNextPage && !isFetchNextPageError,
        loadedCount: rows.length,
        onLoadMore: () => void fetchNextPage(),
    });

    let body;
    if (isLoading) {
        body = (
            <div data-testid="leave-history-skeleton" className="flex flex-col gap-2">
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-16 w-full" />
                ))}
            </div>
        );
    } else if (isError && rows.length === 0) {
        body = (
            <Alert variant="destructive">
                <AlertTriangle aria-hidden="true" />
                <AlertTitle>Riwayat saldo gagal dimuat.</AlertTitle>
                <AlertDescription>
                    <Button variant="outline" size="sm" onClick={() => void refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    } else if (rows.length === 0) {
        body = (
            <div className="flex flex-col items-center gap-2 py-8 text-center">
                <History className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm text-muted-foreground">Belum ada riwayat saldo</p>
            </div>
        );
    } else {
        body = (
            <>
                <ul className="flex flex-col gap-2">
                    {rows.map((entry) => (
                        <HistoryRow key={entry.id} entry={entry} />
                    ))}
                </ul>
                <div ref={sentinelRef} aria-hidden="true" className="h-px w-full" />
                <p aria-live="polite" className="text-center text-xs text-muted-foreground">
                    {rows.length} riwayat dimuat
                </p>
                {isFetchNextPageError ? (
                    // The loaded rows stay; only the next page failed (leave ui.md → States).
                    <Alert variant="destructive">
                        <AlertTriangle aria-hidden="true" />
                        <AlertTitle>Riwayat berikutnya gagal dimuat.</AlertTitle>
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
        <section aria-labelledby="leave-history-heading" className="flex flex-col gap-3">
            <h2 id="leave-history-heading" className="text-base font-semibold">
                Riwayat
            </h2>
            {body}
        </section>
    );
}
