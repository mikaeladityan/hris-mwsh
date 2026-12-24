import { Link } from "@tanstack/react-router";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import { formatNumber, formatWib } from "@/lib/utils";
import { IMPORT_FAILURE_MESSAGES } from "../import.labels";

/** States after which the rows are deleted (BR36), so the row tabs hide. FAILED deletes them too, with no Alert (Q6). */
export const IMPORT_ROWS_GONE_STATUSES: readonly ResponseEmployeeImportBatchDTO["status"][] = ["PUBLISHED", "REJECTED", "CANCELLED", "EXPIRED"];

const Fact = ({ label, value }: { label: string; value: string }) => (
    <div className="flex flex-col gap-0.5">
        <dt className="text-[10px] font-extrabold uppercase text-muted-foreground">{label}</dt>
        <dd className="text-sm text-foreground">{value}</dd>
    </div>
);

/**
 * The state of the batch beyond its counts (`employee/ui.md` → Import batch): the state Alert, the expiry line, the notice
 * for a STAGED batch of another account, the result of PUBLISHED and FAILED, and the note of a rejection.
 * No cell value shows here (BR32).
 */
export function ImportResult({ batch }: { batch: ResponseEmployeeImportBatchDTO }) {
    const waiting = batch.status === "STAGED" || batch.status === "SUBMITTED";
    return (
        <div className="space-y-4">
            {batch.status === "SUBMITTED" && (
                <Alert>
                    <AlertDescription>Batch menunggu persetujuan.</AlertDescription>
                </Alert>
            )}
            {(batch.status === "APPROVED" || batch.status === "PUBLISHING") && (
                <Alert>
                    <AlertDescription>Karyawan sedang dibuat. Halaman ini diperbarui otomatis.</AlertDescription>
                </Alert>
            )}
            {batch.status === "STAGED" && !batch.uploaded_by_me && (
                <Alert>
                    <AlertDescription>{`Batch ini belum diajukan oleh ${batch.uploader_name}. Anda hanya dapat melihatnya.`}</AlertDescription>
                </Alert>
            )}
            {waiting && batch.expiry_days !== undefined && (
                <p className="text-sm text-muted-foreground">{`Batch kedaluwarsa bila tidak ada tindakan dalam ${batch.expiry_days} hari.`}</p>
            )}

            {batch.status === "PUBLISHED" && (
                <section data-testid="import-result" aria-label="Hasil impor" className="space-y-2">
                    <h2 className="text-sm font-bold text-foreground">Hasil impor</h2>
                    <dl className="grid gap-4 sm:grid-cols-3">
                        <Fact label="Karyawan dibuat" value={formatNumber(batch.created_count)} />
                        <Fact label="Dilewati (duplikat)" value={formatNumber(batch.duplicate_rows)} />
                    </dl>
                    {/* A fixed fact of the publish. The design keeps no batch-to-employee link, so no live count shows (EA-AC4). */}
                    {batch.created_count > 0 && (
                        <div className="space-y-1">
                            <p className="text-sm text-foreground">{`${formatNumber(batch.created_count)} akun dibuat. Buat tautan aktivasi dari Daftar Karyawan.`}</p>
                            <Link to="/employee" search={{ account_state: "NOT_ACTIVATED" }} className="text-sm font-medium text-primary hover:underline">
                                Lihat Akun Belum Diaktivasi
                            </Link>
                        </div>
                    )}
                </section>
            )}

            {batch.status === "FAILED" && (
                <section data-testid="import-result" aria-label="Hasil impor">
                    <Alert variant="destructive">
                        <AlertTitle>Impor gagal. Tidak ada karyawan yang dibuat.</AlertTitle>
                        <AlertDescription>
                            <p>{(batch.failed_code && IMPORT_FAILURE_MESSAGES[batch.failed_code]) ?? IMPORT_FAILURE_MESSAGES.INTERNAL}</p>
                            {batch.failed_row_number !== null && <p>{`Baris ${batch.failed_row_number}.`}</p>}
                        </AlertDescription>
                    </Alert>
                </section>
            )}

            {batch.status === "REJECTED" && (
                <section data-testid="import-rejection" aria-label="Alasan penolakan" className="space-y-1">
                    <h2 className="text-sm font-bold text-foreground">Ditolak</h2>
                    <p className="text-sm text-foreground">{batch.decision_reason}</p>
                    <p className="text-xs text-muted-foreground">
                        {batch.decided_by_name}
                        {batch.decided_at ? ` · ${formatWib(batch.decided_at)}` : ""}
                    </p>
                </section>
            )}
        </div>
    );
}
