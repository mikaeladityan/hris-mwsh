import { useEffect, useRef, useState, type DragEvent } from "react";
import { useForm, useWatch } from "react-hook-form";
import { Download, FileUp, Info } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { SelectForm } from "@/components/ui/form/select";
import { usePermissions } from "@/features/auth/use.permissions";
import { useLookupCompanies, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { feedRows } from "@/features/settings/settings-feed";
import { apiErrorCode } from "@/lib/api-error";
import { downloadBlob } from "@/lib/utils";
import { PERMISSIONS } from "@/shared/permissions";
import {
    formatImportFileLimit,
    formatImportRowLimit,
    IMPORT_COLUMN_LABELS,
    IMPORT_TALENTA_PARAMS_REASON,
} from "../import.labels";
import { useImportConfig } from "../use.import";
import { importErrorMessage, useActionImportDownload, useFormImportUpload } from "../use.import-form";
import { ImportValidValues } from "./import-valid-values";

/** The header is in the first line; 8 KiB is far more than the 35 Talenta headers need. */
const HEADER_BYTES = 8192;

type TalentaParamsValues = { company_code: string; work_arrangement: string };

/** The cells of a header line without quotes, a BOM, or edge spaces, in lower case. */
const headerCells = (line: string): string[] =>
    line
        .replace(/^\uFEFF/, "")
        .split(/[,;\t]/)
        .map((cell) => cell.trim().replace(/^"|"$/g, "").trim().toLowerCase());

/** True when the first line equals the Talenta headers in order (UX hint only; the server decides, BR45). */
export function isTalentaHeaderLine(line: string, talentaHeaders: readonly string[] | undefined): boolean {
    if (!talentaHeaders?.length) return false;
    const cells = headerCells(line);
    return cells.length === talentaHeaders.length && talentaHeaders.every((header, index) => header.trim().toLowerCase() === cells[index]);
}

/** Reads the first line of the file in the browser. The file content never leaves the browser through this call. */
function readFirstLine(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result ?? "").split(/\r?\n/, 1)[0] ?? "");
        reader.onerror = () => reject(reader.error);
        reader.readAsText(file.slice(0, HEADER_BYTES));
    });
}

type ImportStepUploadProps = {
    /** Called with the id of the staged batch after a 201. The wizard puts it in the URL. */
    onUploaded: (batchId: string) => void;
};

/** Step 1 Unggah of the import wizard (`employee/ui.md` → Import wizard, step 1). */
export function ImportStepUpload({ onUploaded }: ImportStepUploadProps) {
    const { has } = usePermissions();
    const canImport = has(PERMISSIONS.employee.import);
    const configQuery = useImportConfig();
    const config = configQuery.data;
    const { upload } = useFormImportUpload();
    const { template } = useActionImportDownload();
    const companies = useLookupCompanies({});
    const arrangements = useLookupReferenceItems("work_arrangement", {});

    const inputRef = useRef<HTMLInputElement>(null);
    const [file, setFile] = useState<File | null>(null);
    const [clientError, setClientError] = useState<string | null>(null);
    // `null` while the first line is read; `true` for a Talenta header.
    const [isTalenta, setIsTalenta] = useState<boolean | null>(null);

    const { control } = useForm<TalentaParamsValues>({ defaultValues: { company_code: "", work_arrangement: "" } });
    const [companyCode, workArrangement] = useWatch({ control, name: ["company_code", "work_arrangement"] });

    // A 400 `IMPORT_PARAMETERS_REQUIRED` means the server saw a Talenta file that the hint missed: show the two fields.
    const serverWantsParams = apiErrorCode(upload.error) === "IMPORT_PARAMETERS_REQUIRED";
    const showParams = isTalenta === true || serverWantsParams;
    const paramsReady = !showParams || (companyCode !== "" && workArrangement !== "");

    useEffect(() => {
        if (!file || clientError || !config) return;
        let cancelled = false;
        setIsTalenta(null);
        readFirstLine(file)
            .then((line) => !cancelled && setIsTalenta(isTalentaHeaderLine(line, config.talenta_headers)))
            .catch(() => !cancelled && setIsTalenta(false));
        return () => {
            cancelled = true;
        };
    }, [file, clientError, config]);

    const choose = (next: File | undefined) => {
        upload.reset();
        if (!next) return;
        setFile(next);
        setIsTalenta(null);
        if (!next.name.toLowerCase().endsWith(".csv")) setClientError("Hanya file CSV yang diterima.");
        else if (config && next.size > config.max_file_bytes) setClientError(`Ukuran file melebihi batas ${formatImportFileLimit(config.max_file_bytes)}.`);
        else setClientError(null);
    };

    const onDrop = (event: DragEvent<HTMLDivElement>) => {
        event.preventDefault();
        choose(event.dataTransfer.files[0]);
    };

    const submit = () => {
        if (!file) return;
        upload.mutate(
            { file, params: showParams ? { company_code: companyCode, work_arrangement: workArrangement } : undefined },
            { onSuccess: (batch) => onUploaded(batch.id) },
        );
    };

    const reason = file && showParams && !paramsReady ? IMPORT_TALENTA_PARAMS_REASON : null;
    const canSubmit = Boolean(file) && !clientError && isTalenta !== null && paramsReady && !upload.isPending && Boolean(config);

    return (
        <div className="grid gap-4 lg:grid-cols-2">
            <div className="flex flex-col gap-4">
                {config && (
                    <Alert data-testid="import-rules">
                        <Info />
                        <AlertTitle>Aturan file</AlertTitle>
                        <AlertDescription>
                            <p>
                                File CSV, ukuran maksimal {formatImportFileLimit(config.max_file_bytes)} dan {formatImportRowLimit(config.max_rows)} data. Baris yang diawali
                                tanda # diabaikan.
                            </p>
                            <p>Anda juga dapat mengunggah ekspor Talenta (35 kolom). Format dikenali dari baris judul.</p>
                            <p>Templat HRIS memakai {config.columns.length} kolom, berurutan seperti berikut:</p>
                            <ol className="list-decimal pl-5">
                                {config.columns.map((column) => (
                                    <li key={column.key} data-testid={`import-column-${column.key}`}>
                                        {IMPORT_COLUMN_LABELS[column.key]}
                                        {column.required && <span className="ml-1 text-xs font-semibold text-destructive">wajib</span>}
                                    </li>
                                ))}
                            </ol>
                        </AlertDescription>
                    </Alert>
                )}
                <Alert data-testid="import-sensitive-note">
                    <Info />
                    <AlertDescription>File memuat NIK dan alamat. File tidak disimpan; baris dihapus saat batch selesai atau kedaluwarsa.</AlertDescription>
                </Alert>
                {canImport && (
                    <Card>
                        <CardHeader>
                            <CardTitle className="text-base">Langkah 1: Unggah file</CardTitle>
                        </CardHeader>
                        <CardContent className="flex flex-col gap-4">
                            <Button
                                type="button"
                                variant="outline"
                                className="w-fit"
                                disabled={template.isPending}
                                onClick={() => template.mutate(undefined, { onSuccess: (download) => downloadBlob(download.blob, download.filename) })}
                            >
                                <Download />
                                Unduh Template
                            </Button>
                            <div
                                className="flex flex-col items-center gap-2 rounded-md border border-dashed border-border p-6 text-center"
                                onDragOver={(event) => event.preventDefault()}
                                onDrop={onDrop}
                            >
                                <input
                                    ref={inputRef}
                                    type="file"
                                    className="hidden"
                                    accept=".csv,text/csv"
                                    aria-label="Pilih file CSV"
                                    onChange={(event) => {
                                        choose(event.target.files?.[0]);
                                        event.target.value = "";
                                    }}
                                />
                                <FileUp className="size-6 text-muted-foreground" aria-hidden="true" />
                                <p className="text-sm text-muted-foreground">{file ? file.name : "Seret file CSV ke sini atau pilih file"}</p>
                                <Button type="button" variant="outline" size="sm" onClick={() => inputRef.current?.click()}>
                                    Pilih File
                                </Button>
                            </div>
                            {clientError && (
                                <Alert variant="destructive" data-testid="import-client-error">
                                    <AlertDescription>{clientError}</AlertDescription>
                                </Alert>
                            )}
                            {showParams && (
                                <div data-testid="import-talenta-params" className="grid gap-3 sm:grid-cols-2">
                                    <SelectForm
                                        name="company_code"
                                        control={control}
                                        label="Perusahaan"
                                        required
                                        placeholder="Pilih perusahaan"
                                        isLoading={companies.isLoading}
                                        options={feedRows(companies.data).rows.map((item) => ({ value: item.code, label: `${item.code} - ${item.name}` }))}
                                    />
                                    <SelectForm
                                        name="work_arrangement"
                                        control={control}
                                        label="Mode Kerja"
                                        required
                                        placeholder="Pilih mode kerja"
                                        isLoading={arrangements.isLoading}
                                        options={feedRows(arrangements.data).rows.map((item) => ({ value: item.code, label: item.name }))}
                                    />
                                </div>
                            )}
                            {upload.error && (
                                <Alert variant="destructive" data-testid="import-upload-error">
                                    <AlertTitle>Unggah gagal</AlertTitle>
                                    <AlertDescription>
                                        <p>{importErrorMessage(upload.error)}</p>
                                        <p>Perbaiki file, lalu pilih file dan unggah ulang.</p>
                                    </AlertDescription>
                                </Alert>
                            )}
                            {reason && <p className="text-sm text-muted-foreground">{reason}</p>}
                            <div className="flex items-center gap-3">
                                <Button type="button" disabled={!canSubmit} onClick={submit}>
                                    Unggah
                                </Button>
                                {upload.isPending && <span className="text-sm text-muted-foreground">Memproses file…</span>}
                            </div>
                        </CardContent>
                    </Card>
                )}
            </div>
            <ImportValidValues />
        </div>
    );
}
