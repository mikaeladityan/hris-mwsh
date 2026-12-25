import { useRef, useState, type MutableRefObject } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { TextareaForm } from "@/components/ui/form/text.area";
import { TimeInputForm } from "@/components/ui/form/time-input";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { PanelGuardDialogs } from "@/features/attendance/components/panel-guard-dialogs";
import { zoneLabel } from "@/features/attendance/today.logic";
import { RadioField } from "@/features/permohonan/components/permohonan-form-fields";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { ApiClientError } from "@/lib/api-error";
import {
    OrderFormSchema,
    compensationLocked,
    orderFormDefaults,
    toOrderCreateCommand,
    toOrderPreviewBody,
    type OrderFormOutput,
    type OrderFormValues,
} from "../overtime-order.values";
import { previewLine } from "../overtime.format";
import { COMPENSATION_LABELS } from "../overtime.labels";
import { useFormOvertimeOrderCreate, useOvertimeEmployeeLookup, useOvertimeOrderPreview, type OvertimeOrderCreateSlot } from "../use.overtime";

const COMPENSATION_OPTIONS = Object.entries(COMPENSATION_LABELS).map(([value, label]) => ({ value, label }));
const SAVE_FAILED_MESSAGE = "Perintah belum terkirim. Periksa jaringan lalu coba lagi.";

interface Props {
    slot: OvertimeOrderCreateSlot;
    open: boolean;
    onClose: () => void;
}

/**
 * The side panel `Buat Perintah Lembur` (overtime ui.md → Create as a side panel, DS-F04). The start date comes first: it decides
 * the list of direct reports. The form holds clock times of the work location; the preview and the create call send the same
 * UTC window. The slot lives in the list, so a lost answer survives a close (FS12). The form mounts for each open, and every
 * close path asks the discard question when a field changed (DS-O05).
 */
export function OvertimeCreatePanel({ slot, open, onClose }: Props) {
    const requestClose = useRef<() => void>(onClose);
    return (
        <Sheet open={open} onOpenChange={(next) => (next ? undefined : requestClose.current())}>
            <SheetContent side="right" className="w-full overflow-auto sm:max-w-md" aria-describedby={undefined}>
                {open && <PanelBody slot={slot} onClose={onClose} requestClose={requestClose} />}
            </SheetContent>
        </Sheet>
    );
}

function PanelBody({ slot, onClose, requestClose }: { slot: OvertimeOrderCreateSlot; onClose: () => void; requestClose: MutableRefObject<() => void> }) {
    const write = useFormOvertimeOrderCreate(slot);
    const form = useForm<OrderFormValues>({ resolver: zodResolver(OrderFormSchema), defaultValues: orderFormDefaults() });
    const values = form.watch();
    const [employeeSearch, setEmployeeSearch] = useState("");
    // The zone of the chosen employee on the start date. The lookup row carries it; it stays when a search hides the row.
    const [zone, setZone] = useState<string | undefined>(undefined);
    const lookup = useOvertimeEmployeeLookup(values.start_date ? { work_date: values.start_date, ...(employeeSearch ? { search: employeeSearch } : {}) } : undefined);
    const preview = useOvertimeOrderPreview(toOrderPreviewBody(values, zone));
    const previewProblem = preview.error instanceof ApiClientError && preview.error.status === 422 ? preview.error.message : null;
    const previewFailed = preview.isError && previewProblem === null;
    const locked = compensationLocked(preview.data?.day_type);

    const flow = useSubmitFlow<OrderFormValues, ReturnType<typeof toCommand>, unknown>({
        form,
        write,
        toCommand,
        onSent: onClose,
        failedMessage: SAVE_FAILED_MESSAGE,
    });
    function toCommand(formValues: OrderFormValues) {
        const parsed: OrderFormOutput = OrderFormSchema.parse(formValues);
        if (!zone) throw new Error("Zona waktu karyawan belum diketahui");
        // A workday order is paid (BR1): the read-only field shows `Uang Lembur`, and the wire gets it too.
        return toOrderCreateCommand(locked ? { ...parsed, compensation: "PAY" } : parsed, zone);
    }
    // While the outcome is uncertain or the send runs, every close asks the DS-M07 question (never "Buang").
    const guard = usePanelGuard({ dirty: form.formState.isDirty, hold: flow.uncertain || flow.isSaving, onClose });
    requestClose.current = () => {
        if (flow.isSaving) return;
        guard.requestClose();
    };

    const employees = lookup.data?.items ?? [];
    const chooseEmployee = (id: string) => {
        setZone(employees.find((item) => item.id === id)?.time_zone);
    };
    // A new start date changes the list of direct reports (BR15): the chosen employee goes, and so does its zone.
    // An empty end date follows the start date; an overnight order picks the next day.
    const changeStartDate = (date: string) => {
        if (!form.getValues("end_date")) form.setValue("end_date", date, { shouldDirty: true });
        if (!form.getValues("employee_id")) return;
        form.setValue("employee_id", "", { shouldDirty: true });
        setZone(undefined);
    };

    return (
        <>
            <SheetHeader>
                <SheetTitle>Buat Perintah Lembur</SheetTitle>
                <SheetDescription>Atasan membuat perintah lembur untuk bawahan langsung. Jam memakai zona waktu lokasi kerja karyawan.</SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4 p-4">
                <SubmitFlowNotices flow={flow} />
                {previewProblem && (
                    <Alert variant="destructive" data-testid="overtime-preview-problem">
                        <AlertDescription>{previewProblem}</AlertDescription>
                    </Alert>
                )}
                <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
                    <DatePickerForm
                        name="start_date"
                        control={form.control}
                        label="Tanggal Mulai"
                        required
                        error={form.formState.errors.start_date}
                        onChange={changeStartDate}
                    />
                    <SelectForm
                        name="employee_id"
                        control={form.control}
                        label="Karyawan"
                        placeholder={values.start_date ? "Pilih karyawan" : "Pilih tanggal mulai dulu"}
                        required
                        canSearching
                        disabled={!values.start_date}
                        isLoading={lookup.isLoading}
                        options={employees.map((item) => ({ value: item.id, label: `${item.employee_number} · ${item.name}` }))}
                        onSearchChange={setEmployeeSearch}
                        onValueChange={chooseEmployee}
                        error={form.formState.errors.employee_id}
                    />
                    {zone && <p className="-mt-2 text-xs text-muted-foreground">Zona waktu: {zoneLabel(zone)}</p>}
                    <TimeInputForm name="start_time" control={form.control} label="Jam Mulai" required error={form.formState.errors.start_time} />
                    <DatePickerForm name="end_date" control={form.control} label="Tanggal Selesai" required error={form.formState.errors.end_date} />
                    <TimeInputForm name="end_time" control={form.control} label="Jam Selesai" required error={form.formState.errors.end_time} />
                    {preview.data && (
                        <p role="status" data-testid="overtime-preview-line" className="rounded-md border border-border bg-muted/40 px-3 py-2 text-sm">
                            {previewLine(preview.data, { start_date: values.start_date, end_date: values.end_date })}
                        </p>
                    )}
                    {previewFailed && (
                        <div role="status" className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                            Pemeriksaan jam belum dapat dimuat. Perintah baru menunggu pemeriksaan ini.
                            <Button type="button" variant="outline" size="sm" disabled={preview.isFetching} onClick={() => void preview.refetch()}>
                                Coba Lagi
                            </Button>
                        </div>
                    )}
                    <TextareaForm
                        name="reason"
                        control={form.control}
                        label="Alasan"
                        placeholder="Alasan perintah lembur (10 sampai 1.000 karakter)"
                        rows={3}
                        maxLength={1000}
                        required
                        error={form.formState.errors.reason}
                    />
                    <RadioField
                        label="Kompensasi"
                        idPrefix="overtime-compensation"
                        value={locked ? "PAY" : values.compensation}
                        options={COMPENSATION_OPTIONS}
                        // The day type is unknown until the preview answers: a workday must not take `Cuti Pengganti` (BR1).
                        disabled={locked || (previewFailed && !flow.uncertain)}
                        onChange={(value) => form.setValue("compensation", value, { shouldDirty: true })}
                    />
                    {locked && <p className="-mt-2 text-xs text-muted-foreground">Hari kerja selalu memakai Uang Lembur.</p>}
                </fieldset>
                {/* A new order waits for a good preview. `Kirim Ulang` sends the stored attempt as it is: a later preview must not lock it (FS12). */}
                <Button
                    type="submit"
                    disabled={flow.isSaving || flow.lockedByOther || (!flow.uncertain && (previewProblem !== null || previewFailed || preview.isFetching))}
                >
                    {flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Buat Perintah"}
                </Button>
                <Button type="button" variant="ghost" onClick={() => requestClose.current()} disabled={flow.isSaving}>
                    Batal
                </Button>
            </Form>
            <PanelGuardDialogs guard={guard} />
        </>
    );
}
