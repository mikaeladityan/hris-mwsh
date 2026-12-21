import { useRouterState } from "@tanstack/react-router";
import { Skeleton } from "@/components/ui/skeleton";

/** Default route pending view: a page skeleton while a loader-backed route resolves (#141). */
export function RoutePending() {
    return (
        <div role="status" aria-label="Memuat halaman" aria-busy="true" className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Skeleton className="h-7 w-56" />
                <Skeleton className="h-4 w-80 max-w-full" />
            </div>
            <div className="flex flex-col gap-3 rounded-md border border-border bg-card p-4 md:p-6">
                <div className="flex flex-wrap gap-2">
                    <Skeleton className="h-9 w-64 max-w-full" />
                    <Skeleton className="h-9 w-28" />
                </div>
                <Skeleton className="h-64 w-full" />
            </div>
        </div>
    );
}

/** Thin top bar while the router resolves a navigation; covers every loader-backed route. */
export function NavigationProgress() {
    const pending = useRouterState({ select: (state) => state.status === "pending" });
    if (!pending) return null;
    return (
        <div
            role="progressbar"
            aria-label="Memuat halaman"
            className="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 animate-pulse bg-primary"
        />
    );
}
