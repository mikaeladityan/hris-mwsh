import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom } from "@/shared/store";
import { toDecisionCommand } from "../permohonan-decision.values";
import { formatInstantInZone, formatUnits } from "../permohonan.format";
import { KIND_LABELS } from "../permohonan.labels";
import { useFormPermohonanDecision, usePermohonanDecisionSlot, usePermohonanRequest } from "../use.permohonan";
import { PermohonanDecisionDialog } from "./permohonan-decision-dialog";
import { Attachments, Steps, keyFacts } from "./permohonan-detail";
import { PermohonanStatusBadge } from "./permohonan-status-badge";

const FAILED_MESSAGE = "Keputusan belum terkirim. Coba lagi.";
const STALE_MESSAGE = "Permohonan sudah berubah. Muat ulang halaman ini lalu putuskan lagi.";

/** The facts that the approver decides on, beyond the key facts of the requester's page (ui.md → Decision). */
export function decisionFacts(request: ResponsePermohonanRequestDTO): Array<[string, string]> {
    const facts: Array<[string, string]> = [["Karyawan", `${request.employee_name} (${request.employee_number})`], ...keyFacts(request)];
    const { attendance } = request;
    if (attendance) {
        // The approver may sit in another zone: the moments show in the zone of the work location of the employee (`time_zone`).
        if (attendance.proposed_in) facts.push(["Usulan Jam Masuk", formatInstantInZone(attendance.proposed_in, attendance.time_zone)]);
        if (attendance.proposed_out) facts.push(["Usulan Jam Pulang", formatInstantInZone(attendance.proposed_out, attendance.time_zone)]);
    }
    if (request.cancellation) facts.push(["Hari Dibatalkan", request.cancellation.days.map((day) => day.work_date).join(", ")]);
    if (request.balance) facts.push(["Saldo", `Sisa ${formatUnits(request.balance.available_units)}`]);
    return facts;
}

/** Who the current step waits for, for the read-only note of a request that is not for the viewer. */
function waitingFor(request: ResponsePermohonanRequestDTO): string | null {
    const step = request.steps.find((item) => item.step_order === request.current_step_order);
    return request.status === "PENDING" && step ? (step.approver_name ?? "penyetuju") : null;
}

/**
 * `/permohonan/persetujuan/$id`: object page, display, with the decision pair in the header (permohonan ui.md → Decision;
 * DS-B03). The buttons follow `can_decide` of the server (S10). A request that is not for the viewer shows read only with the reason.
 */
export function PermohonanApprovalDetail({ id }: { id: string }) {
    usePageTitle("Persetujuan Permohonan");
    const navigate = useNavigate();
    const setErr = useSetAtom(errorAtom);
    const { data, error, isLoading, refetch } = usePermohonanRequest(id);
    const slot = usePermohonanDecisionSlot();
    const decide = useFormPermohonanDecision(slot, id);
    const [asking, setAsking] = useState<"APPROVE" | "REJECT" | null>(null);

    const run = async (send: () => Promise<CommandOutcomeResult<ResponsePermohonanRequestDTO>>) => {
        try {
            const result = await send();
            if (result.sent) void navigate({ to: "/permohonan/persetujuan", search: { tab: "waiting", page: 1 } });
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
            <div data-testid="approval-detail-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-32 w-full" />
            </div>
        );
    }
    // A request out of scope and an unknown id answer the same 404 (AC37).
    if (error instanceof ApiClientError && error.status === 404) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <FileQuestion className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm font-semibold">Halaman tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/permohonan/persetujuan" search={{ tab: "waiting", page: 1 }}>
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
                <p className="text-sm font-semibold">Permohonan tidak dapat dimuat. Coba lagi.</p>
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
    const reason = !data.can_decide ? waitingFor(data) : null;

    return (
        <div className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Link to="/permohonan/persetujuan" search={{ tab: "waiting", page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Persetujuan
                </Link>
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col">
                        <h1 className="text-xl font-bold tracking-tight">{KIND_LABELS[data.kind]}</h1>
                        <span className="text-xs text-muted-foreground">{data.reference}</span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        <PermohonanStatusBadge status={data.status} />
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
                {reason && <p className="text-xs text-muted-foreground">Menunggu persetujuan {reason}</p>}
            </div>
            <dl className="grid grid-cols-2 gap-4">
                {decisionFacts(data).map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="break-words text-sm font-medium">{value}</dd>
                    </div>
                ))}
            </dl>
            {data.reason && <p className="break-words text-sm">{data.reason}</p>}
            <Steps steps={data.steps} />
            <Attachments requestId={data.id} attachments={data.attachments} scope="approver" />
            <PermohonanDecisionDialog decision={asking} onClose={() => setAsking(null)} onConfirm={confirm} />
        </div>
    );
}
