import { Link } from "@tanstack/react-router";
import type { ScheduleAssignmentImportResultDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";

/**
 * The part of step 4 that is specific to the assignment import (schedule/ui.md → Result): the number of previous assignments
 * that the job closed (BR43) and the link to the list. The counters and the skipped rows come from the platform.
 */
export function AssignmentImportResult({ result }: { result: ScheduleAssignmentImportResultDTO }) {
    return (
        <section aria-label="Hasil penetapan" className="flex flex-col gap-3">
            <dl className="grid grid-cols-1 gap-3 sm:grid-cols-4">
                <div className="flex flex-col gap-0.5 rounded-md border border-border p-3">
                    <dt className="text-xs text-muted-foreground">Ditutup</dt>
                    <dd className="text-lg font-bold tabular-nums text-foreground">{formatNumber(result.closed)}</dd>
                </div>
            </dl>
            <Link to="/schedule/assignments" className="text-sm font-medium text-primary hover:underline">
                Lihat Penetapan
            </Link>
        </section>
    );
}
