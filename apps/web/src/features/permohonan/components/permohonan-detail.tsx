import { Link } from "@tanstack/react-router";
import { AlertTriangle, ChevronLeft, FileQuestion, Paperclip } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import type { PermohonanAttachmentDTO, ResponsePermohonanRequestDTO } from "@/lib/contract-types";
import { formatDateRange, formatInstant, formatUnits } from "../permohonan.format";
import { ATTENDANCE_KIND_LABELS, DAY_CHANGE_LABELS, DAY_PART_LABELS, KIND_LABELS, STEP_STATUS_LABELS } from "../permohonan.labels";
import { useActionPermohonanAttachmentUrl, useMyPermohonanRequest } from "../use.permohonan";
import { PermohonanDetailActions } from "./permohonan-detail-actions";
import { PermohonanStatusBadge } from "./permohonan-status-badge";

type Fact = [label: string, value: string];

/** At most 5 key facts of the kind (ui.md → Own detail): Jenis, Tanggal, Bagian Hari, Hari, Saldo. */
export function keyFacts(request: ResponsePermohonanRequestDTO): Fact[] {
    const facts: Fact[] = [["Jenis", request.time_off?.type_name ?? KIND_LABELS[request.kind]]];
    if (request.time_off) {
        const { time_off: detail } = request;
        facts.push(["Tanggal", formatDateRange(detail.start_date, detail.end_date)], ["Bagian Hari", DAY_PART_LABELS[detail.day_part]], ["Hari", formatUnits(detail.units)]);
        if (request.balance) facts.push(["Saldo", `Sisa ${formatUnits(request.balance.available_units)}`]);
    } else if (request.day_change) {
        const { day_change: detail } = request;
        facts.push(["Tanggal", formatDateRange(detail.work_date, null)], ["Perubahan", DAY_CHANGE_LABELS[detail.change_kind]]);
        if (detail.custom_start && detail.custom_end) facts.push(["Jam", `${detail.custom_start} - ${detail.custom_end}`]);
    } else if (request.attendance) {
        facts.push(["Perbaikan", ATTENDANCE_KIND_LABELS[request.attendance.attendance_kind]], ["Tanggal", formatDateRange(request.attendance.work_date, null)]);
    } else if (request.cancellation) {
        // Each day is named, so two cancellations with other dates never read the same (tofe-r1-s24-F1).
        facts.push(["Permohonan Asal", request.cancellation.target_reference], ["Tanggal Pembatalan", request.cancellation.days.map((day) => formatDateRange(day.work_date, null)).join(", ")]);
    }
    return facts;
}

const MIME_LABELS: Record<PermohonanAttachmentDTO["mime"], string> = { "image/jpeg": "JPG", "image/png": "PNG", "application/pdf": "PDF" };

const sizeText = (bytes: number): string => (bytes >= 1024 * 1024 ? `${(bytes / (1024 * 1024)).toFixed(1).replace(".", ",")} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`);

/** The employee sees the size of a file; the approver sees its type (ui.md → Own detail, Decision). */
const attachmentMeta = (attachment: PermohonanAttachmentDTO, scope: "me" | "approver"): string | null =>
    scope === "me" ? (attachment.size_bytes ? sizeText(attachment.size_bytes) : null) : (MIME_LABELS[attachment.mime] ?? null);

/** The files of a request. `scope` picks the route that signs the URL: the own route, or the approver route (AC37). */
export function Attachments({ requestId, attachments, scope = "me" }: { requestId: string; attachments: readonly PermohonanAttachmentDTO[]; scope?: "me" | "approver" }) {
    const open = useActionPermohonanAttachmentUrl(requestId, scope);
    if (attachments.length === 0) return null;
    // The popup opens in the click, before the URL arrives, so a popup blocker does not stop it. The URL lives 60 seconds and is never kept.
    const openAttachment = (attachmentId: string) => {
        const popup = window.open("", "_blank");
        open.mutate(attachmentId, {
            onSuccess: ({ url }) => {
                if (popup) popup.location.href = url;
                else window.location.assign(url);
            },
            onError: () => popup?.close(),
        });
    };
    return (
        <section aria-labelledby="permohonan-attachments" className="flex flex-col gap-2">
            <h2 id="permohonan-attachments" className="text-sm font-bold">
                Lampiran
            </h2>
            <ul className="flex flex-col gap-1">
                {attachments.map((attachment) => (
                    <li key={attachment.id}>
                        <Button type="button" variant="ghost" size="sm" className="h-auto max-w-full justify-start gap-2 py-2" disabled={open.isPending} onClick={() => openAttachment(attachment.id)}>
                            <Paperclip aria-hidden className="size-4 shrink-0" />
                            <span className="truncate">{attachment.name}</span>
                            {attachmentMeta(attachment, scope) && <span className="shrink-0 text-xs text-muted-foreground">({attachmentMeta(attachment, scope)})</span>}
                        </Button>
                    </li>
                ))}
            </ul>
            {open.isError && <p role="alert" className="text-xs text-destructive">Lampiran tidak dapat dibuka. Coba lagi.</p>}
        </section>
    );
}

export function Steps({ steps }: { steps: ResponsePermohonanRequestDTO["steps"] }) {
    return (
        <section aria-labelledby="permohonan-steps" className="flex flex-col gap-2">
            <h2 id="permohonan-steps" className="text-sm font-bold">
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

/** `/me/permohonan/$id`: object page, display (ui.md → Own detail). The actions sit in the sticky bar and follow the server flags. */
export function PermohonanDetail({ id }: { id: string }) {
    usePageTitle("Detail Permohonan");
    const { data, error, isLoading, refetch } = useMyPermohonanRequest(id);

    if (isLoading) {
        return (
            <div data-testid="permohonan-detail-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-32 w-full" />
            </div>
        );
    }
    // A foreign row and an unknown id answer the same 404, never 403.
    if (error instanceof ApiClientError && error.status === 404) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <FileQuestion className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm font-semibold">Halaman tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/me/permohonan">Kembali ke Permohonan</Link>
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

    return (
        <div className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Link to="/me/permohonan" className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Permohonan
                </Link>
                <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col">
                        <h1 className="text-xl font-bold tracking-tight">{KIND_LABELS[data.kind]}</h1>
                        <span className="text-xs text-muted-foreground">{data.reference}</span>
                    </div>
                    <PermohonanStatusBadge status={data.status} />
                </div>
            </div>
            <dl className="grid grid-cols-2 gap-4">
                {keyFacts(data).map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="text-sm font-medium">{value}</dd>
                    </div>
                ))}
            </dl>
            {data.reason && <p className="break-words text-sm">{data.reason}</p>}
            <Steps steps={data.steps} />
            <Attachments requestId={data.id} attachments={data.attachments} />
            <div className="sticky bottom-0 -mx-4 flex flex-wrap justify-end gap-2 border-t border-border bg-background px-4 py-3 empty:hidden">
                <PermohonanDetailActions request={data} />
            </div>
        </div>
    );
}
