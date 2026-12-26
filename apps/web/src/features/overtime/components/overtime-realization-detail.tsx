import { Link, useNavigate } from "@tanstack/react-router";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { Can } from "@/components/auth/can";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { formatDateRange, formatInstantInZone } from "@/features/permohonan/permohonan.format";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOvertimeRealizationDTO } from "@/lib/contract-types";
import { PERMISSIONS } from "@/shared/permissions";
import { formatDuration, formatWindowInZone } from "../overtime.format";
import { COMPENSATION_LABELS, DAY_TYPE_LABELS, REALIZATION_STATUS_CLASSES, REALIZATION_STATUS_LABELS } from "../overtime.labels";
import { useOvertimeRealization } from "../use.overtime";
import { OvertimeVerifyForm } from "./overtime-verify-form";

/** The key facts of a realization. The window shows in the zone of the work location of the employee (`time_zone` of the DTO). */
export function realizationFacts(realization: ResponseOvertimeRealizationDTO): Array<[label: string, value: string]> {
    return [
        ["Karyawan", realization.employee_name],
        ["Tanggal", formatDateRange(realization.work_date, null)],
        ["Jam Perintah", formatWindowInZone(realization.window_start, realization.window_end, realization.time_zone)],
        ["Jenis Hari", DAY_TYPE_LABELS[realization.day_type]],
        ["Kompensasi", COMPENSATION_LABELS[realization.compensation]],
        ["Usulan", formatDuration(realization.proposed_minutes)],
        ["Terverifikasi", realization.verified_minutes === null ? "Belum diverifikasi" : formatDuration(realization.verified_minutes)],
    ];
}

/** Every attendance pair that the proposal used, so HR sees the breaks. Times of another employee show in the zone of the record. */
function WorkedIntervals({ realization }: { realization: ResponseOvertimeRealizationDTO }) {
    return (
        <section aria-labelledby="overtime-intervals" className="flex flex-col gap-2">
            <h2 id="overtime-intervals" className="text-sm font-bold">
                Absensi yang Dipakai
            </h2>
            {realization.worked_intervals.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada pasangan absen yang lengkap.</p>
            ) : (
                <ol className="flex flex-col gap-2">
                    {realization.worked_intervals.map((pair, index) => (
                        <li key={`${pair.in}-${pair.out}`} className="grid grid-cols-1 gap-1 rounded-md border border-border px-3 py-2 text-sm sm:grid-cols-3">
                            <span className="font-semibold">Pasangan {index + 1}</span>
                            <span>
                                Absen Masuk <span className="tabular-nums">{formatInstantInZone(pair.in, realization.time_zone)}</span>
                            </span>
                            <span>
                                Absen Pulang <span className="tabular-nums">{formatInstantInZone(pair.out, realization.time_zone)}</span>
                            </span>
                        </li>
                    ))}
                </ol>
            )}
        </section>
    );
}

function History({ realization }: { realization: ResponseOvertimeRealizationDTO }) {
    if (realization.verifications.length === 0) return null;
    return (
        <section aria-labelledby="overtime-history" className="flex flex-col gap-2">
            <h2 id="overtime-history" className="text-sm font-bold">
                Riwayat Verifikasi
            </h2>
            <ol className="flex flex-col gap-2">
                {realization.verifications.map((item) => (
                    <li key={item.revision_no} className="flex flex-col gap-0.5 rounded-md border border-border px-3 py-2 text-sm">
                        <span className="font-semibold">
                            Revisi {item.revision_no}: {formatDuration(item.verified_minutes)}
                        </span>
                        <span className="break-words text-muted-foreground">{item.reason}</span>
                        <span className="text-xs text-muted-foreground">
                            {item.verified_by_name}, {formatInstantInZone(item.created_at, realization.time_zone)}
                        </span>
                    </li>
                ))}
            </ol>
        </section>
    );
}

/**
 * `/lembur/verifikasi/$id`: object page, display, with one decision form (overtime ui.md → Verification; DS-F03). The form shows for
 * `overtime:verify` only; a holder of `overtime:read` reads the page. The server refuses an own realization with 403.
 */
export function OvertimeRealizationDetail({ id }: { id: string }) {
    usePageTitle("Verifikasi Lembur");
    const { data, error, isLoading, refetch } = useOvertimeRealization(id);
    const navigate = useNavigate();

    if (isLoading) {
        return (
            <div data-testid="overtime-realization-skeleton" className="flex flex-col gap-3">
                <Skeleton className="h-6 w-2/3" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }
    if (error instanceof ApiClientError && error.status === 404) {
        return (
            <div className="flex flex-col items-center gap-3 py-10 text-center">
                <FileQuestion className="size-6 text-muted-foreground" aria-hidden="true" />
                <p className="text-sm font-semibold">Realisasi lembur tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/lembur/verifikasi" search={{ page: 1 }}>
                        Kembali ke Verifikasi Lembur
                    </Link>
                </Button>
            </div>
        );
    }
    if (error || !data) {
        return (
            <div className="flex flex-col items-center gap-3 py-10">
                <Alert variant="destructive">
                    <AlertTriangle aria-hidden="true" />
                    <AlertDescription>Realisasi lembur tidak dapat dimuat. Coba lagi.</AlertDescription>
                </Alert>
                <Button variant="outline" size="sm" onClick={() => void refetch()}>
                    Coba Lagi
                </Button>
            </div>
        );
    }

    return (
        <div className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Link to="/lembur/verifikasi" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Verifikasi Lembur
                </Link>
                <div className="flex min-w-0 flex-col gap-1">
                    <h1 className="text-xl font-bold tracking-tight">{data.order_reference}</h1>
                    <StatusPill className={REALIZATION_STATUS_CLASSES[data.status]}>{REALIZATION_STATUS_LABELS[data.status]}</StatusPill>
                </div>
            </div>
            <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                {realizationFacts(data).map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="text-sm font-medium">{value}</dd>
                    </div>
                ))}
            </dl>
            <WorkedIntervals realization={data} />
            <History realization={data} />
            <Can perm={PERMISSIONS.overtime.verify}>
                <OvertimeVerifyForm
                    // Two realizations that were never verified both have `revision_no` 0: the id keeps the typed values apart.
                    key={`${data.id}:${data.revision_no}`}
                    realization={data}
                    reload={() => void refetch()}
                    onBack={() => void navigate({ to: "/lembur/verifikasi", search: { page: 1 } })}
                />
            </Can>
        </div>
    );
}
