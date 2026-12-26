import { listPageCount } from "@hris/shared/lib/boundary";
import { useEffect } from "react";

/**
 * The page a paged list must move to when the URL page lies behind the last page, or `null` when the page is in range.
 * A page can fall behind after a decision, a delete, or a filter change: the rows exist (`total > 0`) but the page is empty.
 * An empty list (`total === 0`) is not out of range: it shows its empty state (DS-F02, DS-G06).
 */
export function lastPageWhenOutOfRange({ page, total, take }: { page: number; total: number; take: number }): number | null {
    if (total <= 0) return null;
    const last = listPageCount(total, take);
    return page > last ? last : null;
}

/**
 * Moves the URL to the last valid page, with the same filters, once the answer for the current page is final.
 * `settled` is false while the list loads or fetches, so a stale answer never moves the page.
 */
export function useReturnToLastPage(params: { page: number; total: number | undefined; take: number; settled: boolean; onPage: (page: number) => void }): void {
    const { page, total, take, settled, onPage } = params;
    const target = settled && total !== undefined ? lastPageWhenOutOfRange({ page, total, take }) : null;
    useEffect(() => {
        if (target !== null) onPage(target);
    }, [target, onPage]);
}
