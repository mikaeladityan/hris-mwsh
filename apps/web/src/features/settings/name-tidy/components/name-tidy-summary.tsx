import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { formatCalendarDate } from "@/lib/utils";
import { formatNameTidySummary } from "../name-tidy.form";
import {
    NAME_TIDY_SUMMARY_EMPTY,
    NAME_TIDY_SUMMARY_ERROR,
    NAME_TIDY_SUMMARY_INVALID,
    NEXT_NONE,
    NEXT_UNKNOWN,
} from "../name-tidy.labels";
import type { NextVersion } from "../name-tidy.next-version";
import type { useNameTidySummary } from "../use.name-tidy";

/** Region "Aturan Saat Ini": the effective rules and the next scheduled version (`ui.md` → Name tidy-up page). */
export function NameTidySummaryCard({ summary }: { summary: ReturnType<typeof useNameTidySummary> }) {
    return (
        <section aria-labelledby="name-tidy-summary-heading" className="flex flex-col gap-2 rounded-md border border-border bg-card p-4">
            <h3 id="name-tidy-summary-heading" className="text-sm font-semibold text-foreground">
                Aturan Saat Ini
            </h3>
            <SummaryBody summary={summary} />
        </section>
    );
}

const nextText = (next: NextVersion): string => {
    if (next.kind === "none") return NEXT_NONE;
    if (next.kind === "unknown") return NEXT_UNKNOWN;
    return `Versi berikutnya mulai ${formatCalendarDate(new Date(next.effective_from))}`;
};

function SummaryError({ summary }: { summary: ReturnType<typeof useNameTidySummary> }) {
    return (
        <Alert variant="destructive">
            <AlertDescription className="flex flex-wrap items-center gap-3">
                <span>{NAME_TIDY_SUMMARY_ERROR}</span>
                <Button type="button" variant="outline" size="sm" onClick={() => void summary.refetch()}>
                    Coba Lagi
                </Button>
            </AlertDescription>
        </Alert>
    );
}

function SummaryBody({ summary }: { summary: ReturnType<typeof useNameTidySummary> }) {
    if (summary.isLoading) return <Skeleton className="h-5 w-64" />;
    if (!summary.data) return <SummaryError summary={summary} />;
    const { current, currentInvalid, next } = summary.data;
    const text = current ? formatNameTidySummary(current) : null;
    return (
        <div className="flex flex-col gap-1">
            {/* A failed re-read keeps the last data on screen and shows the error beside it. */}
            {summary.isError && <SummaryError summary={summary} />}
            {text ? (
                <>
                    <p className="text-sm font-bold text-foreground">{text.words}</p>
                    <p className="text-sm text-foreground">{text.limit}</p>
                </>
            ) : (
                <p className="text-sm font-bold text-foreground">{currentInvalid ? NAME_TIDY_SUMMARY_INVALID : NAME_TIDY_SUMMARY_EMPTY}</p>
            )}
            <p className="text-sm text-muted-foreground">{nextText(next)}</p>
        </div>
    );
}
