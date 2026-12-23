import { useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { Info } from "lucide-react";
import { CsvUploadPanel } from "@/components/import/csv-upload-panel";
import { TableLoadError } from "@/components/table-load-error";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Card, CardContent } from "@/components/ui/card";
import { SelectForm } from "@/components/ui/form/select";
import { Skeleton } from "@/components/ui/skeleton";
import { usePermissions } from "@/features/auth/use.permissions";
import { useLookupCompanies, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { feedRows } from "@/features/settings/settings-feed";
import { apiErrorCode } from "@/lib/api-error";
import { PERMISSIONS } from "@/shared/permissions";
import {
    IMPORT_COLUMN_LABELS,
    IMPORT_READING_HEADER_REASON,
    IMPORT_TALENTA_PARAMS_REASON,
    IMPORT_TEMPLATE_FILENAME,
    IMPORT_TEMPLATE_HREF,
} from "../import.labels";
import { useImportConfig } from "../use.import";
import { importErrorMessage, useFormImportUpload } from "../use.import-form";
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
    /** Called with the id of the staged batch after a successful upload. The wizard puts it in the URL. */
    onUploaded: (batchId: string) => void;
};

/** Step 1 Unggah of the import wizard (`employee/ui.md` → Import wizard, step 1, platform adoption). */
export function ImportStepUpload({ onUploaded }: ImportStepUploadProps) {
    const { has } = usePermissions();
    const canImport = has(PERMISSIONS.employee.import);
    const configQuery = useImportConfig();
    const config = configQuery.data;
    const { upload } = useFormImportUpload();
    const companies = useLookupCompanies({});
    const arrangements = useLookupReferenceItems("work_arrangement", {});

    const [file, setFile] = useState<File | null>(null);
    const [reading, setReading] = useState(false);
    const [isTalenta, setIsTalenta] = useState(false);
    // A newer choice makes the answer of an older read stale.
    const readToken = useRef(0);

    const { control } = useForm<TalentaParamsValues>({ defaultValues: { company_code: "", work_arrangement: "" } });
    const [companyCode, workArrangement] = useWatch({ control, name: ["company_code", "work_arrangement"] });

    // A 400 `IMPORT_PARAMETERS_REQUIRED` means the server saw a Talenta file that the hint missed: show the two fields.
    // The state stays until the user changes the file, so a later error (for example 429) does not hide the fields (BR45).
    const [serverWantsParams, setServerWantsParams] = useState(false);
    const showParams = isTalenta || serverWantsParams || apiErrorCode(upload.error) === "IMPORT_PARAMETERS_REQUIRED";
    const paramsReady = companyCode !== "" && workArrangement !== "";

    const onSelect = (next: File | null) => {
        upload.reset();
        readToken.current += 1;
        const token = readToken.current;
        setFile(next);
        setIsTalenta(false);
        setServerWantsParams(false);
        if (!next) {
            setReading(false);
            return;
        }
        setReading(true);
        readFirstLine(next)
            .then((line) => token === readToken.current && setIsTalenta(isTalentaHeaderLine(line, config?.talenta_headers)))
            .catch(() => token === readToken.current && setIsTalenta(false))
            .finally(() => token === readToken.current && setReading(false));
    };

    const submit = (chosen: File) => {
        upload.mutate(
            { file: chosen, params: showParams ? { company_code: companyCode, work_arrangement: workArrangement } : undefined },
            {
                onSuccess: (batch) => onUploaded(batch.id),
                onError: (error) => {
                    if (apiErrorCode(error) === "IMPORT_PARAMETERS_REQUIRED") setServerWantsParams(true);
                },
            },
        );
    };

    const blockReason = reading ? IMPORT_READING_HEADER_REASON : file && showParams && !paramsReady ? IMPORT_TALENTA_PARAMS_REASON : null;

    const talentaParams = showParams ? (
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
    ) : null;

    return (
        <div className="grid gap-4 lg:grid-cols-2">
            <div className="flex flex-col gap-4">
                {config && (
                    <Alert data-testid="import-rules">
                        <Info />
                        <AlertTitle>Kolom berkas</AlertTitle>
                        <AlertDescription>
                            <p>Baris yang diawali tanda # diabaikan.</p>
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
                {canImport && configQuery.isError && <TableLoadError object="konfigurasi impor" onRetry={() => void configQuery.refetch()} />}
                {canImport && !config && !configQuery.isError && <Skeleton data-testid="import-upload-loading" className="h-64 w-full" />}
                {canImport && config && (
                    <Card>
                        <CardContent className="pt-6">
                            <CsvUploadPanel
                                rules={{
                                    maxBytes: config.max_file_bytes,
                                    maxRows: config.max_rows,
                                    requiredHeaders: config.columns.filter((column) => column.required).map((column) => column.key),
                                }}
                                templateHref={IMPORT_TEMPLATE_HREF}
                                templateFilename={IMPORT_TEMPLATE_FILENAME}
                                onFile={submit}
                                onSelect={onSelect}
                                pending={upload.isPending}
                                error={upload.error ? importErrorMessage(upload.error) : null}
                                uploadExtra={talentaParams}
                                blockReason={blockReason}
                            />
                        </CardContent>
                    </Card>
                )}
            </div>
            <ImportValidValues />
        </div>
    );
}
