import { Link } from "@tanstack/react-router";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import type { EntryImportResultDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";

/**
 * The part of step 4 that is specific to the entry import (calendar/ui.md → Step 4, C-AC69, C-AC79): one row for each change
 * request that the job made, with a link to its page. The counters and the skipped-row table come from the platform.
 */
export function EntryImportRequests({ result }: { result: EntryImportResultDTO }) {
    if (result.requests.length === 0) return null;
    return (
        <section aria-label="Permintaan yang dibuat" className="flex flex-col gap-2">
            <h3 className="text-sm font-bold text-foreground">Permintaan yang dibuat ({formatNumber(result.requests.length)})</h3>
            <div className="overflow-auto rounded-md border border-border">
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Kalender</TableHead>
                            <TableHead className="text-right">Hari</TableHead>
                            <TableHead>
                                <span className="sr-only">Aksi</span>
                            </TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {result.requests.map((request) => (
                            <TableRow key={request.change_id}>
                                <TableCell className="font-medium">{request.calendar.name}</TableCell>
                                <TableCell className="text-right tabular-nums">{formatNumber(request.item_count)}</TableCell>
                                <TableCell className="text-right">
                                    <Link to="/calendar/changes/$id" params={{ id: request.change_id }} className="text-sm font-medium text-primary hover:underline">
                                        Lihat Permintaan
                                    </Link>
                                </TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </div>
        </section>
    );
}

/** A failed run keeps the requests that the job already made (C-AC82). The platform alert does not say it. */
export function EntryImportFailedNote() {
    return (
        <Alert variant="warning">
            <AlertDescription>Permintaan perubahan yang sudah dibuat tetap ada. Periksa daftar permintaan sebelum mengunggah ulang.</AlertDescription>
        </Alert>
    );
}
