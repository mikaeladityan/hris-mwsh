import { useMemo, useRef } from "react";
import { Link } from "@tanstack/react-router";
import { AlertTriangle, ClipboardList } from "lucide-react";
import { PermohonanTabs } from "@/components/employee-shell/permohonan-tabs";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useLoadMoreSentinel } from "@/components/ui/table/use-load-more-sentinel";
import type { PermohonanRequestRowDTO, PermohonanStatusDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { formatDateRange } from "../permohonan.format";
import { KIND_LABELS, STATUS_FILTERS } from "../permohonan.labels";
import { useMyPermohonanRequests } from "../use.permohonan";
import { PermohonanStatusBadge } from "./permohonan-status-badge";

function RequestCard({ row }: { row: PermohonanRequestRowDTO }) {
    return (
        <li>
            <Link
                to="/me/permohonan/$id"
                params={{ id: row.id }}
                data-testid="permohonan-card"
                className="flex items-start justify-between gap-3 rounded-md border border-border bg-background px-3 py-3 hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
                <div className="flex min-w-0 flex-col gap-0.5">
                    <span className="truncate text-sm font-medium">{row.type_name ?? KIND_LABELS[row.kind]}</span>
                    <span className="text-xs text-muted-foreground">{formatDateRange(row.start_date, row.end_date)}</span>
                    <span className="text-[10px] text-muted-foreground">{row.reference}</span>
                </div>
                <PermohonanStatusBadge status={row.status} />
            </Link>
        </li>
    );
}

function StatusChips({ active }: { active: PermohonanStatusDTO | undefined }) {
    return (
        <nav aria-label="Filter status" className="flex flex-wrap gap-2">
            {STATUS_FILTERS.map(({ value, label }) => (
                <Link
                    key={label}
                    to="/me/permohonan"
                    search={value ? { status: value } : {}}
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
 * `/me/permohonan`, tab `Pengajuan`: list report in its phone form (ui.md → Own list). Infinite scroll by page number, no
 * virtualization, at most 100 rows loaded. The primary action `Buat Permohonan` sits above the chips; the empty state holds it
 * when there is no row (DS-F02, DS-B01: one primary action).
 */
export function PermohonanMeList({ status }: { status: PermohonanStatusDTO | undefined }) {
    usePageTitle("Permohonan");
    const { data, isLoading, isError, isFetchNextPageError, refetch, hasNextPage, isFetchingNextPage, fetchNextPage, hasPreviousPage, isFetchingPreviousPage, fetchPreviousPage } =
        useMyPermohonanRequests({
            ...(status ? { status } : {}),
        });
    const sentinelRef = useRef<HTMLDivElement>(null);
    const rows = useMemo(() => data?.pages.flatMap((page) => page.items) ?? [], [data]);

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
            <div data-testid="permohonan-skeleton" className="flex flex-col gap-2">
                {[0, 1, 2].map((index) => (
                    <Skeleton key={index} className="h-20 w-full" />
                ))}
            </div>
        );
    } else if (isError && rows.length === 0) {
        body = (
            <Alert variant="destructive">
                <AlertTriangle aria-hidden="true" />
                <AlertTitle>Permohonan tidak dapat dimuat. Coba lagi.</AlertTitle>
                <AlertDescription>
                    <Button variant="outline" size="sm" onClick={() => void refetch()}>
                        Muat Ulang
                    </Button>
                </AlertDescription>
            </Alert>
        );
    } else if (rows.length === 0) {
        body = (
            <div className="flex flex-col items-center gap-3 py-8 text-center">
                <ClipboardList className="size-6 text-muted-foreground" aria-hidden="true" />
                {status ? (
                    <>
                        <p className="text-sm text-muted-foreground">Tidak ada permohonan untuk filter ini</p>
                        <Button asChild variant="outline" size="sm">
                            <Link to="/me/permohonan" search={{}} replace>
                                Reset Filter
                            </Link>
                        </Button>
                    </>
                ) : (
                    <>
                        <p className="text-sm text-muted-foreground">Belum ada permohonan</p>
                        <Button asChild>
                            <Link to="/me/permohonan/baru" search={{}}>
                                Buat Permohonan
                            </Link>
                        </Button>
                    </>
                )}
            </div>
        );
    } else {
        body = (
            <>
                {/* At most 4 pages stay loaded: after the fifth page the first one is gone, and this button loads it again. */}
                {hasPreviousPage && (
                    <Button variant="outline" size="sm" disabled={isFetchingPreviousPage} onClick={() => void fetchPreviousPage()} className="self-center">
                        {isFetchingPreviousPage ? "Memuat..." : "Muat Sebelumnya"}
                    </Button>
                )}
                <ul className="flex flex-col gap-2">
                    {rows.map((row) => (
                        <RequestCard key={row.id} row={row} />
                    ))}
                </ul>
                <div ref={sentinelRef} aria-hidden="true" className="h-px w-full" />
                <p aria-live="polite" className="text-center text-xs text-muted-foreground">
                    {rows.length} permohonan dimuat
                </p>
                {hasNextPage && (
                    <Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={() => void fetchNextPage()} className="self-center">
                        {isFetchingNextPage ? "Memuat..." : "Muat Lagi"}
                    </Button>
                )}
            </>
        );
    }

    // The action stays above the chips for every state, except where the empty state of a list with no filter holds the same link.
    const emptyHoldsAction = !isLoading && !isError && rows.length === 0 && !status;
    const showAction = !emptyHoldsAction;
    return (
        <div className="flex w-full flex-col gap-4">
            <PermohonanTabs />
            {showAction && (
                <Button asChild className="self-start">
                    <Link to="/me/permohonan/baru" search={{}}>
                        Buat Permohonan
                    </Link>
                </Button>
            )}
            <StatusChips active={status} />
            {body}
        </div>
    );
}
