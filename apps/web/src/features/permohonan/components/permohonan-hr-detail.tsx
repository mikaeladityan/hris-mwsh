import { Link } from "@tanstack/react-router";
import { AlertTriangle, ChevronLeft, FileQuestion } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import { KIND_LABELS } from "../permohonan.labels";
import { usePermohonanRequest } from "../use.permohonan";
import { decisionFacts } from "./permohonan-approval-detail";
import { Attachments, Steps } from "./permohonan-detail";
import { PermohonanStatusBadge } from "./permohonan-status-badge";

/**
 * `/permohonan/$id`: object page, display, read only (permohonan ui.md → HR detail). It has no action: HR decides in the queue
 * and creates from `/permohonan/buat`. The moments of the employee show in the zone of the record (`time_zone` of the DTO).
 */
export function PermohonanHrDetail({ id }: { id: string }) {
    usePageTitle("Detail Permohonan");
    const { data, error, isLoading, refetch } = usePermohonanRequest(id);

    if (isLoading) {
        return (
            <div data-testid="hr-detail-skeleton" className="flex flex-col gap-3">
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
                    <Link to="/permohonan" search={{ page: 1 }}>
                        Kembali ke Daftar Permohonan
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

    return (
        <div className="flex w-full flex-col gap-5">
            <div className="flex flex-col gap-2">
                <Link to="/permohonan" search={{ page: 1 }} className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Daftar Permohonan
                </Link>
                <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="flex min-w-0 flex-col">
                        <h1 className="text-xl font-bold tracking-tight">{KIND_LABELS[data.kind]}</h1>
                        <span className="text-xs text-muted-foreground">{data.reference}</span>
                    </div>
                    <PermohonanStatusBadge status={data.status} />
                </div>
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
        </div>
    );
}
