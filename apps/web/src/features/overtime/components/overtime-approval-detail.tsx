import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponsePermohonanInboxOvertimeOrderDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { PermohonanDecisionDialog } from "@/features/permohonan/components/permohonan-decision-dialog";
import { toDecisionCommand } from "@/features/permohonan/permohonan-decision.values";
import { formatInstant, formatInstantInZone } from "@/features/permohonan/permohonan.format";
import { useFormPermohonanOvertimeDecision, usePermohonanOvertimeDecisionSlot, usePermohonanOvertimeOrder } from "@/features/permohonan/use.permohonan";
import { COMPENSATION_LABELS, DAY_TYPE_LABELS, ORDER_STATUS_CLASSES, ORDER_STATUS_LABELS, STEP_STATUS_LABELS } from "../overtime.labels";

const FAILED_MESSAGE = "Keputusan belum terkirim. Coba lagi.";
const STALE_MESSAGE = "Perintah lembur sudah berubah. Muat ulang halaman ini lalu putuskan lagi.";
const QUEUE_SEARCH = { tab: "waiting", page: 1 } as const;

/** The facts the approver decides on. The window shows in the zone of the work location of the employee (`time_zone`). */
function orderFacts(order: ResponsePermohonanInboxOvertimeOrderDTO): Array<[string, string]> {
    return [
        ["Karyawan", order.employee_name],
        ["Diperintah Oleh", order.created_by_name],
        ["Mulai", formatInstantInZone(order.window_start, order.time_zone)],
        ["Selesai", formatInstantInZone(order.window_end, order.time_zone)],
        ["Jenis Hari", DAY_TYPE_LABELS[order.day_type]],
        ["Kompensasi", COMPENSATION_LABELS[order.compensation]],
    ];
}

function Steps({ steps }: { steps: ResponsePermohonanInboxOvertimeOrderDTO["steps"] }) {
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

/**
 * `/permohonan/persetujuan/lembur/$id`: object page, display, with the decision pair in the header (overtime ui.md → Approval of
 * an order; DS-B03). It reads and decides through the inbox routes of the queue, never `/requests/{id}/decisions`. The buttons
 * follow `can_decide` of the server (S10).
 */
export function OvertimeApprovalDetail({ id }: { id: string }) {
    usePageTitle("Persetujuan Lembur");
    const navigate = useNavigate();
    const setErr = useSetAtom(errorAtom);
    const { data, error, isLoading, refetch } = usePermohonanOvertimeOrder(id);
    const slot = usePermohonanOvertimeDecisionSlot();
    const decide = useFormPermohonanOvertimeDecision(slot, id);
    const [asking, setAsking] = useState<"APPROVE" | "REJECT" | null>(null);

    const run = async (send: () => Promise<CommandOutcomeResult<ResponsePermohonanInboxOvertimeOrderDTO>>) => {
        try {
            const result = await send();
            if (result.sent) void navigate({ to: "/permohonan/persetujuan", search: QUEUE_SEARCH });
        } catch (failure) {
            if (failure instanceof ApiOutcomeUnknownError && failure.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
            // An uncertain outcome keeps the attempt: the header now shows `Kirim Ulang`.
            if (classifyMutationOutcome(failure) === "uncertain") return;
            decide.settle();
            if (failure instanceof ApiClientError && failure.status === 409) {
                void refetch();
                return setErr({ message: STALE_MESSAGE });
            }
            setErr({ message: failure instanceof Error && failure.message ? failure.message : FAILED_MESSAGE });
        }
    };

    if (isLoading) {
        return (
            <div data-testid="overtime-approval-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-32 w-full" />
            </div>
        );
    }
    // An order out of scope and an unknown id answer the same 404.
    if (error instanceof ApiClientError && error.status === 404) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <FileQuestion className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm font-semibold">Halaman tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/permohonan/persetujuan" search={QUEUE_SEARCH}>
                        Kembali ke Persetujuan
                    </Link>
                </Button>
            </div>
        );
    }
    if (error || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
                <p className="text-sm font-semibold">Perintah lembur tidak dapat dimuat. Coba lagi.</p>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Muat Ulang
                </Button>
            </div>
        );
    }

    const confirm = async (decision: "APPROVE" | "REJECT", note: string): Promise<string | null> => {
        const step = data.current_step_order;
        if (step === null) return STALE_MESSAGE;
        const checked = toDecisionCommand(decision, step, note);
        if (!checked.ok) return checked.message;
        setAsking(null);
        await run(() => decide.submit({ id, body: checked.command }));
        return null;
    };

    return (
        <div className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Link to="/permohonan/persetujuan" search={QUEUE_SEARCH} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Persetujuan
                </Link>
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col">
                        <h1 className="text-xl font-bold tracking-tight">Perintah Lembur</h1>
                        <span className="text-xs text-muted-foreground">{data.reference}</span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        <StatusPill className={ORDER_STATUS_CLASSES[data.status]}>{ORDER_STATUS_LABELS[data.status]}</StatusPill>
                        {decide.uncertain ? (
                            <Button type="button" variant="outline" disabled={decide.isSaving} onClick={() => void run(decide.resend)}>
                                {decide.isSaving ? "Mengirim..." : "Kirim Ulang"}
                            </Button>
                        ) : (
                            data.can_decide && (
                                <>
                                    <Button type="button" variant="success" disabled={decide.isSaving || decide.lockedByOther} onClick={() => setAsking("APPROVE")}>
                                        Setujui
                                    </Button>
                                    <Button type="button" variant="destructive" disabled={decide.isSaving || decide.lockedByOther} onClick={() => setAsking("REJECT")}>
                                        Tolak
                                    </Button>
                                </>
                            )
                        )}
                    </div>
                </div>
            </div>
            <dl className="grid grid-cols-2 gap-4">
                {orderFacts(data).map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="break-words text-sm font-medium">{value}</dd>
                    </div>
                ))}
            </dl>
            <p className="break-words text-sm">{data.reason}</p>
            <Steps steps={data.steps} />
            <PermohonanDecisionDialog subject="perintah lembur" decision={asking} onClose={() => setAsking(null)} onConfirm={confirm} />
        </div>
    );
}
