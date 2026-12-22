import { Alert, AlertDescription } from "@/components/ui/alert";
import type { ResponseCalendarDTO } from "@/lib/contract-types";
import { getAllPermissions } from "@/shared/permissions";

type Flow = ResponseCalendarDTO["approval_flow"];

const PERMISSION_LABELS = new Map(getAllPermissions().map((entry) => [entry.key, entry.description]));
export const permissionLabel = (key: string): string => PERMISSION_LABELS.get(key) ?? key;

/**
 * The effective approval flow of a calendar, read only (C-AC8): one line per step with the approver and the time limit,
 * and an alert for a step that has no active holder. The change form shows the same block as its flow preview.
 */
export function ApprovalFlow({ flow }: { flow: Flow }) {
    return (
        <section aria-label="Alur Persetujuan" className="space-y-2">
            <h2 className="text-sm font-bold text-foreground">Alur Persetujuan</h2>
            {flow.steps.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada langkah persetujuan.</p>
            ) : (
                <ol className="space-y-1">
                    {flow.steps.map((step) => (
                        <li key={step.step_order} className="text-sm text-foreground">
                            <span className="font-bold">Langkah {step.step_order}</span> · {permissionLabel(step.approver_permission)}
                            {step.time_limit_hours !== null && <span className="text-muted-foreground"> · batas {step.time_limit_hours} jam</span>}
                        </li>
                    ))}
                </ol>
            )}
            {flow.warnings.map((warning) => (
                <Alert key={`${warning.code}-${warning.step_order}`} variant="destructive">
                    <AlertDescription>Langkah {warning.step_order} belum punya penyetuju aktif. Permintaan tidak bisa diputuskan.</AlertDescription>
                </Alert>
            ))}
        </section>
    );
}
