import { useState } from "react";
import { Link, notFound } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { usePageTitle } from "@/components/providers/page-title";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill } from "@/components/ui/status-pill";
import { usePermissions } from "@/features/auth/use.permissions";
import { ApiClientError } from "@/lib/api-error";
import { formatWib } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import { IMPORT_STATUS_LABELS, IMPORT_STATUS_STYLES } from "../import.labels";
import { useImportBatch } from "../use.import";
import { ImportCounts } from "./import-counts";
import { ImportCredentials } from "./import-credentials-button";
import { ImportDecisionDialogs, type ImportDecision } from "./import-decision-dialogs";
import { ImportNewPositions } from "./import-new-positions";
import { ImportResult, IMPORT_ROWS_GONE_STATUSES } from "./import-result";
import { ImportRowsTable } from "./import-rows-table";

const Fact = ({ label, value }: { label: string; value: string }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{value}</dd>
    </div>
);

/**
 * `/employee/import/batches/$id`: object page, display mode (`employee/ui.md` → Import batch; DS-F03). The page polls
 * while a worker moves the batch. The controls follow the state, the key, and the owner of the batch.
 */
export function ImportBatchDetail({ id }: { id: string }) {
    const { has } = usePermissions();
    const detail = useImportBatch(id);
    const [decision, setDecision] = useState<ImportDecision>(null);
    const batch = detail.data;
    usePageTitle(batch ? batch.reference : "Batch Impor");

    if (detail.isError) {
        // A missing or out-of-scope batch is the standard not-found page (BR25, ADR 0035).
        if (detail.error instanceof ApiClientError && detail.error.status === 404) throw notFound();
        return <TableLoadError object="batch impor" onRetry={() => void detail.refetch()} />;
    }
    if (!batch) {
        return (
            <div className="flex flex-col gap-4" aria-busy="true">
                <Skeleton className="h-8 w-72" />
                <Skeleton className="h-40 w-full" />
            </div>
        );
    }

    const canApprove = has(PERMISSIONS.employee.importApprove) && batch.status === "SUBMITTED";
    const ownerCan = has(PERMISSIONS.employee.import) && batch.uploaded_by_me;
    const canCancel = ownerCan && (batch.status === "STAGED" || batch.status === "SUBMITTED");
    const canContinue = ownerCan && batch.status === "STAGED";
    const rowsGone = IMPORT_ROWS_GONE_STATUSES.includes(batch.status);
    const hasRows = !rowsGone && batch.status !== "FAILED";

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-2">
                <Link to="/employee/import/batches" className="inline-flex w-fit items-center gap-1 text-xs font-medium text-muted-foreground hover:text-foreground">
                    <ChevronLeft aria-hidden className="size-4" /> Riwayat Impor
                </Link>
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-3">
                        <h1 className="text-2xl font-bold tracking-tight md:text-[28px]">{batch.reference}</h1>
                        <StatusPill className={IMPORT_STATUS_STYLES[batch.status]}>{IMPORT_STATUS_LABELS[batch.status]}</StatusPill>
                    </div>
                    <div className="flex items-center gap-2">
                        {canContinue && (
                            <Button asChild variant="outline">
                                <Link to="/employee/import" search={{ batch: batch.id }}>
                                    Lanjutkan
                                </Link>
                            </Button>
                        )}
                        {canCancel && (
                            <Button type="button" variant="outline" onClick={() => setDecision("cancel")}>
                                Batalkan Batch
                            </Button>
                        )}
                        {canApprove && (
                            <>
                                <Button type="button" variant="outline" onClick={() => setDecision("reject")}>
                                    Tolak
                                </Button>
                                <Button type="button" variant="success" onClick={() => setDecision("approve")}>
                                    Setujui
                                </Button>
                            </>
                        )}
                    </div>
                </div>
                <dl data-testid="import-key-facts" className="grid gap-4 sm:grid-cols-3 lg:grid-cols-5">
                    <Fact label="Pengunggah" value={batch.uploader_name} />
                    <Fact label="Diunggah" value={formatWib(batch.created_at)} />
                    <Fact label="Perusahaan" value={batch.companies.map((company) => company.code).join(", ")} />
                    <Fact label="Versi Template" value={String(batch.template_version)} />
                    <Fact label="Baris" value={String(batch.total_rows)} />
                </dl>
            </div>

            <ImportResult batch={batch} />
            <ImportCredentials batch={batch} />
            <ImportCounts batch={batch} />
            {(batch.status === "STAGED" || batch.status === "SUBMITTED") && <ImportNewPositions batch={batch} />}
            {rowsGone && (
                <Alert>
                    <AlertDescription>Baris sudah dihapus saat batch selesai.</AlertDescription>
                </Alert>
            )}
            {hasRows && <ImportRowsTable batch={batch} />}

            <ImportDecisionDialogs batch={batch} decision={decision} onClose={() => setDecision(null)} />
        </div>
    );
}
