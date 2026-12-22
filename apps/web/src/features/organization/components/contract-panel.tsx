import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm } from "@/components/ui/form/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import {
    RequestContractCreateBaseSchema,
    toRequestContractCreate,
    type RequestContractCreateFormValues,
} from "@hris/shared/organization/contract.schema";
import { addMonthsLastDay } from "../contract-dates";
import { useContractCreateSlot, useContractTypeLookup, useFormContractCreate, type ContractCreateCommand } from "../use.organization";

type FormValues = Omit<RequestContractCreateFormValues, "idempotency_key">;
type Write = ReturnType<typeof useFormContractCreate>;

// The session command adds one `idempotency_key` per attempt (FS10, FS12), so the form holds none. The end date rule
// of `RequestContractCreateSchema` stays the same here: the refined schema cannot be narrowed in Zod 4.
const ContractFormSchema = RequestContractCreateBaseSchema.omit({ idempotency_key: true }).refine(
    (value) => !value.last_day || value.last_day >= value.start_date,
    { message: "Hari terakhir tidak boleh sebelum tanggal mulai", path: ["last_day"] },
);

/** The wire command without the key the form never owns. */
function toCommand(values: ReturnType<typeof ContractFormSchema.parse>): ContractCreateCommand {
    const { idempotency_key, ...command } = toRequestContractCreate({ ...values, idempotency_key: "" });
    void idempotency_key;
    return command;
}

type Props = { employeeId: string; open: boolean; onClose: () => void };

/**
 * Side panel "Tambah Kontrak" (organization/ui.md; DS-F04). One attempt slot lives here, in the component that stays
 * mounted while the panel is closed. The panel cannot close while the save runs or its outcome is not sure (DS-M07).
 */
export function ContractPanel({ employeeId, open, onClose }: Props) {
    const slot = useContractCreateSlot();
    const write = useFormContractCreate(slot, employeeId);
    const busy = write.isSaving || write.uncertain;

    return (
        <Sheet open={open} onOpenChange={(next) => !next && !busy && onClose()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {open && <ContractPanelBody write={write} onClose={onClose} />}
            </SheetContent>
        </Sheet>
    );
}

function ContractPanelBody({ write, onClose }: { write: Write; onClose: () => void }) {
    const types = useContractTypeLookup();
    const form = useForm<FormValues>({
        resolver: zodResolver(ContractFormSchema),
        defaultValues: { contract_type_id: "", contract_number: "", start_date: "", last_day: "" },
    });
    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => toCommand(ContractFormSchema.parse(values)),
        onSent: onClose,
        failedMessage: "Kontrak belum tersimpan. Coba lagi.",
        // An overlap with another live contract shows on the start date (O-AC24).
        conflictField: "start_date",
        // The cap of fixed-term days and the end date rules show on the end date (O-AC27, O-AC28).
        unprocessableField: "last_day",
    });

    const activeTypes = (types.data?.items ?? []).filter((type) => type.active);
    const typeId = form.watch("contract_type_id");
    const start = form.watch("start_date");
    const type = activeTypes.find((item) => item.id === typeId);
    const hasEndDate = type?.category !== "PERMANENT";
    const lastDayDirty = form.formState.dirtyFields.last_day;

    // The end date follows the type and the start date until HR picks a date by hand (BR18, O-AC26).
    useEffect(() => {
        if (!type) return;
        if (type.category === "PERMANENT") return form.setValue("last_day", "");
        if (lastDayDirty || !start || !type.default_months) return;
        form.setValue("last_day", addMonthsLastDay(start, type.default_months));
    }, [type, start, lastDayDirty, form]);

    const errors = form.formState.errors;
    return (
        <Form methods={form} onSubmit={flow.onSubmit} noValidate className="flex min-h-0 flex-1 flex-col">
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">Tambah Kontrak</SheetTitle>
                <SheetDescription>Kontrak baru menutup kontrak berjalan yang belum berakhir pada hari sebelum tanggal mulai.</SheetDescription>
            </SheetHeader>
            <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                <SubmitFlowNotices flow={flow} />
                <fieldset disabled={flow.readOnly} className="contents">
                    <SelectForm control={form.control} name="contract_type_id" label="Jenis Kontrak" placeholder="Pilih jenis kontrak" options={activeTypes.map((item) => ({ value: item.id, label: item.name }))} isLoading={types.isLoading} canSearching required error={errors.contract_type_id} />
                    <InputForm control={form.control} name="contract_number" label="Nomor Kontrak" maxLength={100} required error={errors.contract_number} />
                    <DatePickerForm control={form.control} name="start_date" label="Tanggal Mulai" required error={errors.start_date} />
                    {hasEndDate && (
                        <DatePickerForm control={form.control} name="last_day" label="Tanggal Akhir" required={type?.category === "FIXED_TERM"} clearable error={errors.last_day} />
                    )}
                </fieldset>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                <Button type="button" variant="outline" onClick={onClose} disabled={flow.isSaving || flow.uncertain}>
                    Batal
                </Button>
                <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
                    {flow.submitLabel}
                </Button>
            </SheetFooter>
        </Form>
    );
}
