import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { formatCalendarDate } from "@/lib/utils";
import { formatQuietHoursSummary } from "../quiet-hours.labels";
import type { useQuietHoursSummary } from "../use.quiet-hours";

const INVALID_TEXT = "Nilai tersimpan tidak valid. Jam tenang tidak berlaku.";

/** Region "Nilai Saat Ini": the effective value and the next scheduled version (`ui.md` → Quiet hours page). */
export function QuietHoursSummaryCard({ summary }: { summary: ReturnType<typeof useQuietHoursSummary> }) {
    return (
        <section aria-labelledby="quiet-hours-summary-heading" className="flex flex-col gap-2 rounded-md border border-border bg-card p-4">
            <h3 id="quiet-hours-summary-heading" className="text-sm font-semibold text-foreground">
                Nilai Saat Ini
            </h3>
            <SummaryBody summary={summary} />
        </section>
    );
}

function SummaryBody({ summary }: { summary: ReturnType<typeof useQuietHoursSummary> }) {
    if (summary.isLoading) return <Skeleton className="h-5 w-64" />;
    if (summary.isError || !summary.data) {
        return (
            <Alert variant="destructive">
                <AlertDescription className="flex flex-wrap items-center gap-3">
                    <span>Nilai jam tenang gagal dimuat.</span>
                    <Button type="button" variant="outline" size="sm" onClick={() => void summary.refetch()}>
                        Coba Lagi
                    </Button>
                </AlertDescription>
            </Alert>
        );
    }
    const { current, currentInvalid, next } = summary.data;
    return (
        <div className="flex flex-col gap-1">
            <p className="text-sm font-bold text-foreground">{currentInvalid ? INVALID_TEXT : formatQuietHoursSummary(current)}</p>
            {current === null && <p className="text-sm text-muted-foreground">Push dikirim tanpa jam tenang.</p>}
            {next && (
                <p className="text-sm text-muted-foreground">
                    Versi berikutnya mulai {formatCalendarDate(new Date(next.effective_from))}:{" "}
                    {next.value ? formatQuietHoursSummary(next.value) : INVALID_TEXT}
                </p>
            )}
        </div>
    );
}
