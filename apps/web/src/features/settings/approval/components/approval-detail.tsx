import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useAtomValue } from "jotai";
import { ChevronLeft } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { InfoField } from "@/components/ui/info-field";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { currentUserAtom } from "@/features/auth/auth.store";
import { FeedError } from "@/features/settings/components/feed-state";
import { ImpactSummary } from "@/features/settings/components/impact-summary";
import type { ResponseSettingsChangeDetailDTO } from "@/lib/contract-types";
import { formatCalendarDate, formatWib } from "@/lib/utils";
import { CHANGE_ACTION_LABELS, formatScope } from "@/features/settings/parameter/parameter.labels";
import { formatChangeValue } from "../approval-tabs";
import { CHANGE_STATUS_LABELS, CHANGE_STATUS_STYLES, STEP_STATUS_LABELS, TARGET_TYPE_LABELS } from "../approval.labels";
import { useApprovalDecisionSlot, useApprovalDetail, type DecisionSlot } from "../use.approval";
import { ApproveDialog } from "./approve-dialog";
import { RejectDialog } from "./reject-dialog";

type Detail = ResponseSettingsChangeDetailDTO;

/** Approval detail (`ui.md` → Detail): object page in display mode, with the decision pair in the footer (DS-B03). */
export function ApprovalDetail({ changeId }: { changeId: string }) {
    const detail = useApprovalDetail(changeId);
    // The decision attempt lives here: this component stays mounted while the dialogs and the footer hide (FS12).
    const decisionSlot = useApprovalDecisionSlot();
    const user = useAtomValue(currentUserAtom);

    if (detail.isLoading) return <Skeleton className="h-64 w-full" />;
    if (detail.isError || !detail.data) {
        return <FeedError message="Perubahan gagal dimuat." onRetry={() => void detail.refetch()} />;
    }
    const change = detail.data;
    const statusText =
        change.status === "pending"
            ? `${CHANGE_STATUS_LABELS.pending} (Langkah ${change.current_step} dari ${change.step_count})`
            : CHANGE_STATUS_LABELS[change.status];
    const isMaker = change.status === "pending" && user?.id === change.maker.id;

    return (
        <div className="flex w-full flex-col gap-5">
            <header className="flex flex-col gap-3">
                <Link to="/system-settings/approvals" className="inline-flex w-fit items-center gap-1 text-sm text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" />
                    Persetujuan
                </Link>
                <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-xl font-bold tracking-tight text-foreground">
                        {"Perubahan "}
                        <span className="font-mono">{change.target_key}</span>
                    </h2>
                    <StatusPill className={CHANGE_STATUS_STYLES[change.status]}>{statusText}</StatusPill>
                </div>
                <p className="text-sm text-muted-foreground">{change.target_name}</p>
            </header>

            {isMaker && (
                <Alert variant="warning">
                    <AlertTitle>Anda yang mengajukan perubahan ini</AlertTitle>
                    <AlertDescription>Penyetuju lain harus memutuskan perubahan ini.</AlertDescription>
                </Alert>
            )}
            {change.status === "expired" && (
                <Alert variant="warning">
                    <AlertTitle>Perubahan kedaluwarsa</AlertTitle>
                    <AlertDescription>
                        {change.decided_at ? `Kedaluwarsa pada ${formatWib(change.decided_at)}.` : "Tanggal mulai sudah lewat."}
                    </AlertDescription>
                </Alert>
            )}

            <dl className="grid gap-4 rounded-md border border-border bg-card p-4 sm:grid-cols-2 lg:grid-cols-6">
                <InfoField label="Jenis">{TARGET_TYPE_LABELS[change.target_type]}</InfoField>
                <InfoField label="Aksi">{CHANGE_ACTION_LABELS[change.action]}</InfoField>
                <InfoField label="Cakupan">{formatScope(change.scope)}</InfoField>
                <InfoField label="Berlaku Mulai">{formatCalendarDate(new Date(change.effective_from))}</InfoField>
                <InfoField label="Pengaju">{change.maker.name}</InfoField>
                <InfoField label="Diajukan">{formatWib(change.submitted_at)}</InfoField>
            </dl>

            <ChangeSection change={change} />

            <section aria-labelledby="impact-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                <h3 id="impact-heading" className="text-sm font-semibold text-foreground">Dampak</h3>
                <ImpactSummary impact={change.impact} unit={null} />
            </section>

            <StepsSection change={change} />

            {change.can_decide && <DecisionFooter change={change} slot={decisionSlot} />}
        </div>
    );
}

/** Old and new value as plain text, never as HTML (AB10), and the reason. */
function ChangeSection({ change }: { change: Detail }) {
    return (
        <section aria-labelledby="change-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
            <h3 id="change-heading" className="text-sm font-semibold text-foreground">Perubahan</h3>
            <div className="grid gap-4 sm:grid-cols-2">
                <ValueBlock label="Nilai Lama" value={change.old_value} />
                <ValueBlock label="Nilai Baru" value={change.new_value} />
            </div>
            <InfoField label="Alasan">
                <span className="whitespace-pre-wrap font-normal">{change.reason}</span>
            </InfoField>
        </section>
    );
}

function ValueBlock({ label, value }: { label: string; value: unknown }) {
    return (
        <div>
            <div className="mb-0.5 text-[10px] font-black uppercase tracking-widest text-muted-foreground">{label}</div>
            <pre role="group" aria-label={label} className="whitespace-pre-wrap break-words rounded-md bg-muted p-2 font-sans text-sm text-foreground">
                {formatChangeValue(value)}
            </pre>
        </div>
    );
}

function StepsSection({ change }: { change: Detail }) {
    return (
        <section aria-labelledby="steps-heading" className="flex flex-col gap-3">
            <h3 id="steps-heading" className="text-sm font-semibold text-foreground">Langkah Persetujuan</h3>
            <Table aria-label="Langkah Persetujuan">
                <TableHeader>
                    <TableRow>
                        <TableHead>Langkah</TableHead>
                        <TableHead>Penyetuju</TableHead>
                        <TableHead>Status</TableHead>
                        <TableHead>Diputuskan Oleh</TableHead>
                        <TableHead>Diputuskan</TableHead>
                        <TableHead>Batas Waktu</TableHead>
                        <TableHead>Catatan</TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {change.steps.map((step) => (
                        <TableRow key={step.order}>
                            <TableCell className="tabular-nums">{step.order}</TableCell>
                            <TableCell className="font-mono text-xs">{step.approver_permission ?? "Atasan Langsung"}</TableCell>
                            <TableCell>{STEP_STATUS_LABELS[step.status]}</TableCell>
                            <TableCell>{step.decided_by?.name ?? "—"}</TableCell>
                            <TableCell className="tabular-nums">{step.decided_at ? formatWib(step.decided_at) : "—"}</TableCell>
                            <TableCell className="tabular-nums">{step.due_at ? formatWib(step.due_at) : "—"}</TableCell>
                            <TableCell className="whitespace-normal">{step.note ?? "—"}</TableCell>
                        </TableRow>
                    ))}
                </TableBody>
            </Table>
        </section>
    );
}

/** The decision pair (DS-B03). It shows only when the API says `can_decide`; the API still decides. */
function DecisionFooter({ change, slot }: { change: Detail; slot: DecisionSlot }) {
    const navigate = useNavigate();
    const [dialog, setDialog] = useState<"approve" | "reject" | null>(null);
    const backToList = () => void navigate({ to: "/system-settings/approvals" });
    return (
        <>
            <div className="flex justify-end gap-2">
                <Button type="button" variant="destructive" onClick={() => setDialog("reject")}>
                    Tolak
                </Button>
                <Button type="button" className="font-bold" onClick={() => setDialog("approve")}>
                    Setujui
                </Button>
            </div>
            <ApproveDialog change={change} slot={slot} open={dialog === "approve"} onOpenChange={(open) => setDialog(open ? "approve" : null)} onDecided={backToList} />
            <RejectDialog change={change} slot={slot} open={dialog === "reject"} onOpenChange={(open) => setDialog(open ? "reject" : null)} onDecided={backToList} />
        </>
    );
}
