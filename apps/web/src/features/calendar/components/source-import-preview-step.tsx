import { Link } from "@tanstack/react-router";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { SourceImportPreviewDTO, SourceImportResultDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";

/**
 * The part of step 2 that is specific to the source import (calendar/ui.md → Page `/calendar/source/import`, C-AC49, C-AC87): the
 * years that the file covers with the number of days, and the alert that a file with error rows is never run (BR54).
 */
export function SourceImportYears({ preview }: { preview: SourceImportPreviewDTO }) {
    return (
        <div className="flex flex-col gap-3">
            {preview.error_rows > 0 ? (
                <Alert variant="destructive">
                    <AlertDescription>Berkas sumber dijalankan utuh. Perbaiki {formatNumber(preview.error_rows)} baris galat, lalu unggah ulang.</AlertDescription>
                </Alert>
            ) : null}
            {preview.years.length > 0 ? (
                <section aria-label="Tahun dalam berkas" className="flex flex-col gap-2">
                    <h3 className="text-sm font-bold text-foreground">Tahun dalam berkas ({formatNumber(preview.years.length)})</h3>
                    <div className="overflow-auto rounded-md border border-border">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Tahun</TableHead>
                                    <TableHead className="text-right">Hari</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {preview.years.map((year) => (
                                    <TableRow key={year.year}>
                                        <TableCell className="font-medium tabular-nums">{year.year}</TableCell>
                                        <TableCell className="text-right tabular-nums">{formatNumber(year.day_count)}</TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </div>
                </section>
            ) : null}
        </div>
    );
}

/** Step 4 of a completed run: the run id, the requests made, and the link to the worklist (C-AC64, C-AC67). */
export function SourceImportResult({ result }: { result: SourceImportResultDTO }) {
    return (
        <section aria-label="Hasil sinkronisasi" className="flex flex-col gap-2">
            <dl className="grid gap-3 sm:grid-cols-2">
                <div className="flex flex-col gap-0.5 rounded-md border border-border p-3">
                    <dt className="text-xs text-muted-foreground">ID proses</dt>
                    <dd className="break-all text-sm text-foreground">{result.run_id}</dd>
                </div>
                <div className="flex flex-col gap-0.5 rounded-md border border-border p-3">
                    <dt className="text-xs text-muted-foreground">Permintaan perubahan dibuat</dt>
                    <dd className="text-lg font-bold tabular-nums text-foreground">{formatNumber(result.requests_created)}</dd>
                </div>
            </dl>
            <Link to="/calendar/changes" search={{ scope: "waiting_me" }} className="w-fit text-sm font-medium text-primary hover:underline">
                Lihat Perubahan
            </Link>
        </section>
    );
}

/** A failed run stores no snapshot (C-AC67). The platform alert does not say it. */
export function SourceImportFailedNote() {
    return (
        <Alert variant="warning">
            <AlertDescription>Tidak ada data sumber yang tersimpan. Data lama tetap berlaku. Unggah berkas lagi.</AlertDescription>
        </Alert>
    );
}
