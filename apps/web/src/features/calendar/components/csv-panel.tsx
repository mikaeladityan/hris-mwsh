import { useRef, useState, type ChangeEvent } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent } from "@/components/ui/sheet";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import {
    RequestCalendarSourceCsvFormSchema,
    toRequestCalendarSourceCsv,
    type RequestCalendarSourceCsvFormValues,
} from "@hris/shared/calendar/source-csv.schema";
import { SOURCE_CSV_ERRORS, SOURCE_CSV_TOO_LARGE_MESSAGE } from "../calendar.labels";
import { csvLineErrors, type CsvLineError } from "../source-csv-upload";
import { useActionSourceCsv } from "../use.calendar";
import { PanelFrame } from "./panel-frame";

type Props = { open: boolean; onClose: () => void };

/** Reads a file as text. `FileReader` works in every browser and in the test DOM. */
const readText = (file: File): Promise<string> =>
    new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(typeof reader.result === "string" ? reader.result : "");
        reader.onerror = () => reject(reader.error);
        reader.readAsText(file);
    });

/**
 * Side panel "Unggah CSV SKB" (calendar/ui.md → CSV panel; DS-F04): one file, one primary action "Unggah". Open it only for
 * a holder of `calendar:manage`; the API `RequirePerm` stays the authority.
 */
export function CsvPanel({ open, onClose }: Props) {
    return (
        <Sheet open={open} onOpenChange={(next) => !next && onClose()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">{open && <CsvBody onClose={onClose} />}</SheetContent>
        </Sheet>
    );
}

function CsvBody({ onClose }: Pick<Props, "onClose">) {
    const { upload } = useActionSourceCsv();
    const inputRef = useRef<HTMLInputElement>(null);
    const [fileName, setFileName] = useState<string | null>(null);
    const [lineErrors, setLineErrors] = useState<CsvLineError[]>([]);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const form = useForm<RequestCalendarSourceCsvFormValues>({
        resolver: zodResolver(RequestCalendarSourceCsvFormSchema),
        defaultValues: { csv_text: "" },
    });
    const fieldError = form.formState.errors.csv_text?.message;

    const onPick = async (event: ChangeEvent<HTMLInputElement>) => {
        const file = event.target.files?.[0];
        if (!file) return;
        setLineErrors([]);
        setFormMessage(null);
        // The name shows only after the text is in the form, so a visible name means the file can be sent.
        form.setValue("csv_text", await readText(file), { shouldDirty: true, shouldValidate: true });
        setFileName(file.name);
    };

    const onSubmit = form.handleSubmit(async (values) => {
        setLineErrors([]);
        setFormMessage(null);
        try {
            await upload.mutateAsync(toRequestCalendarSourceCsv(RequestCalendarSourceCsvFormSchema.parse(values)));
            onClose();
        } catch (error) {
            if (!(error instanceof ApiClientError)) return setFormMessage("Berkas gagal diunggah. Coba lagi.");
            if (error.status === 413) return setFormMessage(SOURCE_CSV_TOO_LARGE_MESSAGE);
            if (error.status === 422) {
                const lines = csvLineErrors(error);
                if (lines.length > 0) return setLineErrors(lines);
                return setFormMessage(error.message || "Isi berkas tidak valid.");
            }
            if (error.status === 409) return setFormMessage(SOURCE_CSV_ERRORS[apiErrorCode(error) ?? ""] ?? error.message);
            // Other statuses reached the toast in the hook.
        }
    });

    return (
        <PanelFrame
            title="Unggah CSV SKB"
            description="Kolom: date, kind (NATIONAL_HOLIDAY atau COLLECTIVE_LEAVE), name. Maksimal 64 KB."
            form={form}
            onSubmit={onSubmit}
            submitLabel="Unggah"
            pending={upload.isPending}
            formMessage={formMessage}
            onClose={onClose}
        >
            <div className="flex flex-col gap-2">
                <span className="text-xs font-bold text-foreground">
                    Berkas CSV <span className="text-destructive">*</span>
                </span>
                <input ref={inputRef} type="file" accept=".csv,text/csv" className="hidden" aria-label="Berkas CSV" onChange={(event) => void onPick(event)} />
                <div className="flex flex-wrap items-center gap-3">
                    <Button type="button" variant="outline" onClick={() => inputRef.current?.click()}>
                        Pilih Berkas
                    </Button>
                    <span className="text-sm text-muted-foreground">{fileName ?? "Belum ada berkas dipilih."}</span>
                </div>
                {fieldError && (
                    <p role="alert" className="text-xs text-destructive">
                        {fieldError}
                    </p>
                )}
            </div>
            {lineErrors.length > 0 && (
                <section aria-label="Baris yang salah" className="flex flex-col gap-1 rounded-md border border-destructive/25 bg-destructive/10 p-3 text-xs text-destructive">
                    <p className="font-bold">Berkas ditolak. Tidak ada data yang disimpan.</p>
                    <ul className="list-disc pl-4">
                        {lineErrors.map((item) => (
                            <li key={`${item.line}-${item.code}`}>
                                Baris {item.line}: {item.code}
                            </li>
                        ))}
                    </ul>
                </section>
            )}
        </PanelFrame>
    );
}
