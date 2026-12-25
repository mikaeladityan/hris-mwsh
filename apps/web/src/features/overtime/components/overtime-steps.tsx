import { formatInstant } from "@/features/permohonan/permohonan.format";
import type { OvertimeStepDTO } from "@/lib/contract-types";
import { STEP_STATUS_LABELS } from "../overtime.labels";

/** The approval steps of an order: the approver, the status, the decision time, and the note. */
export function OvertimeSteps({ steps }: { steps: readonly OvertimeStepDTO[] }) {
    return (
        <section aria-labelledby="overtime-steps" className="flex flex-col gap-2">
            <h2 id="overtime-steps" className="text-sm font-bold">
                Persetujuan
            </h2>
            <ol className="flex flex-col gap-2">
                {steps.map((step) => (
                    <li key={step.step_order} className="rounded-md border border-border px-3 py-2 text-sm">
                        <div className="flex items-center justify-between gap-2">
                            <span className="font-medium">{step.approver_name ?? "Menunggu penyetuju"}</span>
                            <span className="text-xs text-muted-foreground">{STEP_STATUS_LABELS[step.status]}</span>
                        </div>
                        {step.decided_at && <p className="text-xs text-muted-foreground">{formatInstant(step.decided_at)}</p>}
                        {step.note && <p className="mt-1 break-words text-xs">{step.note}</p>}
                    </li>
                ))}
            </ol>
        </section>
    );
}
