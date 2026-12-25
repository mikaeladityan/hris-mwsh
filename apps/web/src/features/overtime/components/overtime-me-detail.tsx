import { Link } from "@tanstack/react-router";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseOvertimeMyOrderDTO } from "@/lib/contract-types";
import { formatDateRange } from "@/features/permohonan/permohonan.format";
import { formatDuration, formatWindowInZone } from "../overtime.format";
import { COMPENSATION_LABELS, DAY_TYPE_LABELS } from "../overtime.labels";
import { useMyOvertimeOrder } from "../use.overtime";
import { OvertimeMeActions } from "./overtime-me-actions";
import { OvertimeStatusBadge } from "./overtime-status-badge";
import { OvertimeSteps } from "./overtime-steps";

/** The key facts of the own order (ui.md → Own order detail): Tanggal, Jam, Durasi, Jenis Hari, Kompensasi. */
export function orderKeyFacts(order: ResponseOvertimeMyOrderDTO): Array<[label: string, value: string]> {
    return [
        ["Tanggal", formatDateRange(order.work_date, null)],
        ["Jam", formatWindowInZone(order.window_start, order.window_end, order.time_zone)],
        ["Durasi", formatDuration(order.window_minutes)],
        ["Jenis Hari", DAY_TYPE_LABELS[order.day_type]],
        ["Kompensasi", COMPENSATION_LABELS[order.compensation]],
    ];
}

/** `/me/permohonan/lembur/$id`: object page, display (overtime ui.md → Own order detail). The actions sit in the sticky bar. */
export function OvertimeMeDetail({ id }: { id: string }) {
    usePageTitle("Detail Perintah Lembur");
    const { data, error, isLoading, refetch } = useMyOvertimeOrder(id);

    if (isLoading) {
        return (
            <div data-testid="overtime-detail-skeleton" className="flex flex-col gap-3">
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
                <p className="text-sm font-semibold">Perintah tidak ditemukan.</p>
                <Button asChild variant="outline" size="sm">
                    <Link to="/me/permohonan/lembur">Kembali ke Lembur</Link>
                </Button>
            </div>
        );
    }
    // The page error shows only while no data exists. A failed reload keeps the page and `OvertimeMeActions`, which holds the
    // attempt slot and its `Kirim Ulang` (FS12, DS-M07).
    if (!data) {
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
            {error && (
                <Alert variant="destructive">
                    <AlertTriangle aria-hidden="true" />
                    <AlertTitle>Data terbaru gagal dimuat.</AlertTitle>
                    <AlertDescription>
                        <Button variant="outline" size="sm" onClick={() => void refetch()}>
                            Coba Lagi
                        </Button>
                    </AlertDescription>
                </Alert>
            )}
            <div className="flex flex-col gap-2">
                <Link to="/me/permohonan/lembur" className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Lembur
                </Link>
                <div className="flex items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col">
                        <h1 className="text-xl font-bold tracking-tight">Perintah Lembur</h1>
                        <span className="text-xs text-muted-foreground">{data.reference}</span>
                    </div>
                    <OvertimeStatusBadge status={data.status} />
                </div>
            </div>
            <dl className="grid grid-cols-2 gap-4">
                {orderKeyFacts(data).map(([label, value]) => (
                    <div key={label} className="flex flex-col gap-0.5">
                        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
                        <dd className="text-sm font-medium">{value}</dd>
                    </div>
                ))}
            </dl>
            <p className="break-words text-sm">{data.reason}</p>
            <OvertimeSteps steps={data.steps} />
            <div className="sticky bottom-0 -mx-4 flex flex-wrap justify-end gap-2 border-t border-border bg-background px-4 py-3 empty:hidden">
                <OvertimeMeActions order={data} reload={() => void refetch()} />
            </div>
        </div>
    );
}
