import { useEffect, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useSetAtom } from "jotai";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { SESSION_CHANGED_MESSAGE } from "@/hooks/use-submit-flow";
import { ApiClientError, ApiOutcomeUnknownError, apiErrorCode } from "@/lib/api-error";
import type { ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { PERMISSIONS } from "@/shared/permissions";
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
/** 409 `STALE_STEP`: the approver saw another step than the current one. The request may still be open, so the text never says it is decided. */
const STALE_STEP_MESSAGE = "Langkah persetujuan sudah berubah. Muat ulang halaman ini lalu putuskan lagi.";

/** The facts that the approver decides on, beyond the key facts of the requester's page (ui.md → Decision). */
export function decisionFacts(request: ResponsePermohonanRequestDTO): Array<[string, string]> {
    const facts: Array<[string, string]> = [["Karyawan", `${request.employee_name} (${request.employee_number})`], ...keyFacts(request)];
    const { attendance } = request;
    if (attendance) {
        // The approver may sit in another zone: the moments show in the zone of the work location of the employee (`time_zone`).
        if (attendance.proposed_in) facts.push(["Usulan Jam Masuk", formatInstantInZone(attendance.proposed_in, attendance.time_zone)]);
        if (attendance.proposed_out) facts.push(["Usulan Jam Pulang", formatInstantInZone(attendance.proposed_out, attendance.time_zone)]);
    }
    if (request.balance) facts.push(["Saldo", `Sisa ${formatUnits(request.balance.available_units)}`]);
    return facts;
}

/** Who the current step waits for, for the read-only note of a request that is not for the viewer. */
function waitingFor(request: ResponsePermohonanRequestDTO): string | null {
    const step = request.steps.find((item) => item.step_order === request.current_step_order);
    return request.status === "PENDING" && step ? (step.approver_name ?? "penyetuju") : null;
}

interface Props {
    id: string;
}

interface BackLinkProps {
    toQueue: boolean;
    className?: string;
    children: (label: string) => ReactNode;
}

/** The back link goes to the queue only for a caller who may open it; a reader with `permohonan:read` alone goes to the list. */
function BackLink({ toQueue, className, children }: BackLinkProps) {
    return toQueue ? (
        <Link to="/permohonan/persetujuan" search={{ tab: "waiting", page: 1 }} className={className}>
            {children("Persetujuan")}
        </Link>
    ) : (
        <Link to="/permohonan" search={{ page: 1 }} className={className}>
            {children("Daftar Permohonan")}
        </Link>
    );
}

/** The decision that the approver confirms: the kind, the request, and the step that were on screen when the dialog opened (AC29). */
interface Asking {
    decision: "APPROVE" | "REJECT";
    requestId: string;
    stepOrder: number | null;
}

/**
 * `/permohonan/persetujuan/$id`: object page, display, with the decision pair in the header (permohonan ui.md → Decision;
 * DS-B03). The buttons follow `can_decide` of the server (S10). A request that is not for the viewer shows read only with the reason.
 */
export function PermohonanApprovalDetail({ id }: Props) {
    usePageTitle("Persetujuan Permohonan");
    const navigate = useNavigate();
    const setErr = useSetAtom(errorAtom);
    const { hasAny } = usePermissions();
    const toQueue = hasAny([PERMISSIONS.permohonan.approve, PERMISSIONS.permohonan.hrStepApprove, PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.hrStepApprove]);
    const { data, error, isLoading, refetch } = usePermohonanRequest(id);
    const slot = usePermohonanDecisionSlot();
    const decide = useFormPermohonanDecision(slot, id);
    const [asking, setAsking] = useState<Asking | null>(null);
    // The data can change while the dialog is open (another approver decided, the step moved). The approver never confirms a step
    // that the dialog did not show: a change of the step or of `can_decide` closes the dialog and says so.
    const stepNow = data?.current_step_order ?? null;
    const canDecideNow = data?.can_decide ?? false;
    useEffect(() => {
        if (!asking) return;
        // Another request opened in the same page: the dialog belongs to the old one and closes without a message.
        if (asking.requestId !== id) return setAsking(null);
        if (asking.stepOrder !== stepNow || !canDecideNow) {
            setAsking(null);
            setErr({ message: STALE_MESSAGE });
        }
    }, [asking, id, stepNow, canDecideNow, setErr]);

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
                return setErr({ message: apiErrorCode(failure) === "STALE_STEP" ? STALE_STEP_MESSAGE : STALE_MESSAGE });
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
                    <BackLink toQueue={toQueue}>{(label) => `Kembali ke ${label}`}</BackLink>
                </Button>
            </div>
        );
    }
    if (error || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10">
                <Alert variant="destructive">
                    <AlertTriangle aria-hidden="true" />
                    <AlertDescription>Permohonan tidak dapat dimuat. Coba lagi.</AlertDescription>
                </Alert>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Muat Ulang
                </Button>
            </div>
        );
    }

    const confirm = async (decision: "APPROVE" | "REJECT", note: string): Promise<string | null> => {
        // The step of the dialog, never the latest one of the data (AC29).
        const step = asking?.stepOrder ?? null;
        // The request of the dialog, never the one that the page shows now: the mutation goes to `id` (tofe-r2-r2-s6-F1).
        if (asking?.requestId !== id || data.id !== id) return STALE_MESSAGE;
        if (step === null || step !== data.current_step_order || !data.can_decide) return STALE_MESSAGE;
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
                <BackLink toQueue={toQueue} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    {(label) => (
                        <>
                            <ChevronLeft aria-hidden className="size-4" /> {label}
                        </>
                    )}
                </BackLink>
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
                                    <Button type="button" variant="success" disabled={decide.isSaving || decide.lockedByOther} onClick={() => setAsking({ decision: "APPROVE", requestId: data.id, stepOrder: data.current_step_order })}>
                                        Setujui
                                    </Button>
                                    <Button type="button" variant="destructive" disabled={decide.isSaving || decide.lockedByOther} onClick={() => setAsking({ decision: "REJECT", requestId: data.id, stepOrder: data.current_step_order })}>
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
            <PermohonanDecisionDialog decision={asking?.decision ?? null} onClose={() => setAsking(null)} onConfirm={confirm} />
        </div>
    );
}
