import type { RefObject } from "react";
import { Button } from "@/components/ui/button";

export interface LoadMoreState {
    /** Total rows on the server, not the loaded count. */
    total: number;
    hasNextPage: boolean;
    isFetchingNextPage: boolean;
    onLoadMore: () => void;
}

/**
 * Last row of a list: the sentinel for auto-load, the counter, and the fallback button
 * for keyboard and screen reader users (FU04).
 */
export function LoadMoreStatus({
    loaded,
    total,
    hasNextPage,
    isFetchingNextPage,
    onLoadMore,
    sentinelRef,
    className,
}: LoadMoreState & {
    loaded: number;
    sentinelRef: RefObject<HTMLDivElement | null>;
    className?: string;
}) {
    return (
        <div className={className}>
            <div ref={sentinelRef} aria-hidden="true" className="h-px w-full" />
            <div className="flex items-center justify-between gap-4 px-4 py-3">
                <p aria-live="polite" className="text-xs text-muted-foreground">
                    Menampilkan <span className="font-bold text-foreground">{loaded}</span> dari{" "}
                    <span className="font-bold text-foreground">{total}</span>
                </p>
                {hasNextPage && (
                    <Button variant="outline" size="sm" disabled={isFetchingNextPage} onClick={onLoadMore}>
                        {isFetchingNextPage ? "Memuat..." : "Muat lagi"}
                    </Button>
                )}
            </div>
        </div>
    );
}
