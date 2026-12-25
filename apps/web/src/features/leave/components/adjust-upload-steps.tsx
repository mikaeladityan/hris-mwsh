import type { RefObject } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ImportRowErrors } from "@/components/import/import-row-errors";
import { TemplateDownloadButton } from "@/components/import/template-download-button";
import type { LeaveAdjustmentImportPreviewDTO } from "@/lib/contract-types";
import { formatNumber } from "@/lib/utils";
import { LEAVE_IMPORT_MESSAGES } from "../leave.import.messages";
import { LEAVE_IMPORT_TEMPLATE_FILENAME, LEAVE_IMPORT_TEMPLATE_PATH } from "../leave.import.rules";

interface PickProps {
    control: unknown;
    reasonError: { message?: string } | undefined;
    file: File | null;
    fileMessage: string | null;
    inputRef: RefObject<HTMLInputElement | null>;
    onTake: (files: FileList | null) => void;
    pending: boolean;
    onCancel: () => void;
}

/** Step 1 `Pilih Berkas` (leave ui.md → Upload wizard): the template link, the file, and the one reason for every row. */
export function PickStep({ control, reasonError, file, fileMessage, inputRef, onTake, pending, onCancel }: PickProps) {
    return (
        <div className="flex flex-col gap-4">
            <h2 className="text-base font-bold text-foreground">Pilih Berkas</h2>
            <p className="text-sm text-muted-foreground">
                Berkas CSV berisi nomor karyawan dan jumlah hari untuk Cuti Tahunan. Maksimal 5 MiB. Satu alasan berlaku untuk semua baris.
            </p>
            <div>
                <TemplateDownloadButton href={LEAVE_IMPORT_TEMPLATE_PATH} filename={LEAVE_IMPORT_TEMPLATE_FILENAME} />
            </div>
            <div className="flex flex-col gap-1.5">
                <span className="block text-[10px] font-extrabold uppercase text-muted-foreground">
                    Berkas CSV<span className="ml-1 text-destructive">*</span>
                </span>
                <input
                    ref={inputRef}
                    type="file"
                    className="hidden"
                    accept=".csv,text/csv"
                    aria-label="Pilih berkas CSV"
                    onChange={(event) => {
                        onTake(event.target.files);
                        // Clear the value so that the same berkas can be chosen again after a fix.
                        event.target.value = "";
                    }}
                />
                <div className="flex flex-col items-start justify-between gap-3 rounded-md border border-dashed border-border p-4 sm:flex-row sm:items-center">
                    <p className="text-sm text-muted-foreground">
                        {file ? <span className="font-medium text-foreground">{file.name}</span> : "Belum ada berkas yang dipilih."}
                    </p>
                    <Button type="button" variant="outline" disabled={pending} onClick={() => inputRef.current?.click()}>
                        Pilih Berkas
                    </Button>
                </div>
                {fileMessage ? (
                    <p id="leave-file-error" role="alert" className="text-xs text-destructive">
                        {fileMessage}
                    </p>
                ) : null}
            </div>
            <TextareaForm control={control} name="reason" label="Alasan untuk semua baris" rows={3} maxLength={1000} required error={reasonError} />
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
                <Button type="button" variant="outline" disabled={pending} onClick={onCancel}>
                    Batal
                </Button>
                <Button type="submit" disabled={!file || pending}>
                    {pending ? "Memproses…" : "Lanjut"}
                </Button>
            </div>
        </div>
    );
}

function Count({ label, value }: { label: string; value: number }) {
    return (
        <div className="flex flex-col gap-0.5 rounded-md border border-border p-3">
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="text-lg font-bold tabular-nums text-foreground">{formatNumber(value)}</dd>
        </div>
    );
}

function SampleTable({ preview }: { preview: LeaveAdjustmentImportPreviewDTO }) {
    if (preview.sample_rows.length === 0) return null;
    return (
        <div className="flex flex-col gap-2">
            <p className="text-sm font-medium text-foreground">Sampel baris valid ({preview.sample_rows.length})</p>
            <div className="overflow-auto rounded-md border border-border">
                <Table>
                    <TableHeader>
                        <TableRow>
                            {preview.headers.map((header) => (
                                <TableHead key={header}>{header}</TableHead>
                            ))}
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {preview.sample_rows.map((row) => (
                            <TableRow key={row.row_number}>
                                {preview.headers.map((header) => (
                                    <TableCell key={header}>{row.cells[header] ?? ""}</TableCell>
                                ))}
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            </div>
        </div>
    );
}

interface ReviewProps {
    preview: LeaveAdjustmentImportPreviewDTO;
    onBack: () => void;
    onNext: () => void;
}

/** Step 2 `Tinjau`: the counts, the first valid rows, and the row issues in a table (never a toast, AC21). */
export function ReviewStep({ preview, onBack, onNext }: ReviewProps) {
    const noValidRows = preview.valid_rows <= 0;
    return (
        <div className="flex flex-col gap-4">
            <h2 className="text-base font-bold text-foreground">Tinjau Pratinjau</h2>
            <dl role="group" aria-label="Ringkasan pratinjau" className="grid grid-cols-3 gap-3">
                <Count label="Baris" value={preview.total_rows} />
                <Count label="Valid" value={preview.valid_rows} />
                <Count label="Dilewati" value={preview.error_rows} />
            </dl>
            {noValidRows ? (
                <Alert variant="destructive">
                    <AlertDescription>Tidak ada baris yang valid</AlertDescription>
                </Alert>
            ) : preview.error_rows > 0 ? (
                <Alert variant="warning">
                    <AlertDescription>{formatNumber(preview.error_rows)} baris punya masalah dan akan dilewati.</AlertDescription>
                </Alert>
            ) : null}
            <SampleTable preview={preview} />
            <ImportRowErrors issues={preview.issues} total={preview.issues_total} messages={LEAVE_IMPORT_MESSAGES} />
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
                <Button type="button" variant="outline" onClick={onBack}>
                    Kembali
                </Button>
                <Button type="button" disabled={noValidRows} onClick={onNext}>
                    Lanjut
                </Button>
            </div>
        </div>
    );
}

interface SummaryProps {
    preview: LeaveAdjustmentImportPreviewDTO;
    executeError: string | null;
    isExecuting: boolean;
    onBack: () => void;
    onExecute: () => void;
}

/** Step 3 `Ringkasan`: a read-only summary and the one primary action `Jalankan Penyesuaian` (DS-F05). */
export function SummaryStep({ preview, executeError, isExecuting, onBack, onExecute }: SummaryProps) {
    return (
        <div className="flex flex-col gap-4">
            <h2 className="text-base font-bold text-foreground">Ringkasan Penyesuaian</h2>
            <dl className="grid gap-3 text-sm">
                <div className="flex flex-col gap-0.5">
                    <dt className="text-xs text-muted-foreground">Baris</dt>
                    <dd className="text-foreground">{formatNumber(preview.valid_rows)} baris akan disesuaikan.</dd>
                    <dd className="text-foreground">{formatNumber(preview.error_rows)} baris dilewati.</dd>
                </div>
                <div className="flex flex-col gap-0.5">
                    <dt className="text-xs text-muted-foreground">Alasan</dt>
                    <dd className="whitespace-pre-wrap text-foreground">{preview.reason}</dd>
                </div>
            </dl>
            {executeError ? (
                <Alert variant="destructive">
                    <AlertDescription>{executeError}</AlertDescription>
                </Alert>
            ) : null}
            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:items-center sm:justify-between">
                <Button type="button" variant="outline" disabled={isExecuting} onClick={onBack}>
                    Kembali
                </Button>
                <Button type="button" disabled={preview.valid_rows <= 0 || isExecuting} onClick={onExecute}>
                    {isExecuting ? "Memproses…" : "Jalankan Penyesuaian"}
                </Button>
            </div>
        </div>
    );
}
