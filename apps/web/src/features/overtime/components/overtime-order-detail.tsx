import { Link } from "@tanstack/react-router";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOvertimeOrderDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import { formatDuration, formatWindowInZone } from "../overtime.format";
import { COMPENSATION_LABELS, DAY_TYPE_LABELS } from "../overtime.labels";
import { useOvertimeOrder } from "../use.overtime";
import { OvertimeOrderActions } from "./overtime-order-actions";
import { OvertimeStatusBadge } from "./overtime-status-badge";
import { OvertimeSteps } from "./overtime-steps";

/** The key facts of an order (ui.md → Order detail). The window shows in the zone of the work location of the employee. */
export function orderFacts(order: ResponseOvertimeOrderDTO): Array<[label: string, value: string]> {
    return [
        ["Karyawan", `${order.employee_number} · ${order.employee_name}`],
        ["Dibuat Oleh", order.created_by_name],
        ["Tanggal", formatDateRange(order.work_date, null)],
        ["Jam", formatWindowInZone(order.window_start, order.window_end, order.time_zone)],
        ["Durasi", formatDuration(order.window_minutes)],
        ["Jenis Hari", DAY_TYPE_LABELS[order.day_type]],
        ["Kompensasi", COMPENSATION_LABELS[order.compensation]],
    ];
}

function Realization({ realization }: { realization: NonNullable<ResponseOvertimeOrderDTO["realization"]> }) {
    return (
        <section aria-labelledby="overtime-realization" className="flex flex-col gap-2">
            <h2 id="overtime-realization" className="text-sm font-bold">
                Realisasi
            </h2>
            <dl className="grid grid-cols-2 gap-4 rounded-md border border-border px-3 py-2">
                <div className="flex flex-col gap-0.5">
                    <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Usulan</dt>
                    <dd className="text-sm font-medium">{formatDuration(realization.proposed_minutes)}</dd>
                </div>
                <div className="flex flex-col gap-0.5">
                    <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">Terverifikasi</dt>
                    <dd className="text-sm font-medium">{realization.verified_minutes === null ? "Belum diverifikasi" : formatDuration(realization.verified_minutes)}</dd>
                </div>
            </dl>
        </section>
    );
}

/**
 * `/lembur/perintah/$id`: object page, display (overtime ui.md → Order detail). The only header action is `Batalkan Perintah`. An
 * approver whose step waits sees the link to the Antrean Persetujuan (AC5); the decision itself is made there, never here.
 */
export function OvertimeOrderDetail({ id }: { id: string }) {
    usePageTitle("Detail Perintah Lembur");
    const { data, error, isLoading, refetch } = useOvertimeOrder(id);

    if (isLoading) {
        return (
            <div data-testid="overtime-detail-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }
    // An order outside the scope and a missing order answer the same 404 (api.md).
    if (error instanceof ApiClientError && error.status === 404) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <FileQuestion className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm font-semibold">Perintah tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/lembur/perintah" search={{ page: 1 }}>
                        Kembali ke Perintah Lembur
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
                    Coba Lagi
                </Button>
            </div>
        );
    }

    return (
        <div className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Link to="/lembur/perintah" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Perintah Lembur
                </Link>
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col gap-1">
                        <h1 className="text-xl font-bold tracking-tight">{data.reference}</h1>
                        <OvertimeStatusBadge status={data.status} />
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                        {data.my_step_order !== null && (
                            <Can anyOf={[PERMISSIONS.overtime.orderApprove, PERMISSIONS.overtime.hrStepApprove]}>
                                <Button asChild variant="link">
                                    <Link to="/permohonan/persetujuan/lembur/$id" params={{ id: data.id }}>
                                        Buka di Antrean Persetujuan
                                    </Link>
                                </Button>
                            </Can>
                        )}
                        <Can perm={PERMISSIONS.overtime.orderCreate}>
                            <OvertimeOrderActions order={data} reload={() => void refetch()} />
                        </Can>
                    </div>
                </div>
            </div>
            <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {orderFacts(data).map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="text-sm font-medium">{value}</dd>
                    </div>
                ))}
            </dl>
            <p className="break-words text-sm">{data.reason}</p>
            <OvertimeSteps steps={data.steps} />
            {data.realization && <Realization realization={data.realization} />}
        </div>
    );
}
