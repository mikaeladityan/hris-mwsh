import { useMemo } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Label } from "@/components/ui/label";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { PermohonanCancellationClaimDTO } from "@/lib/contract-types";
import {
    cancellationFormDefaults,
    cancellationFormSchemaFor,
    claimKey,
    toCancellationCommand,
    type CancellationFormValues,
} from "../cancellation-form.values";
import { formatDateRange } from "../permohonan.format";
import { DAY_PART_LABELS } from "../permohonan.labels";
import { useFormPermohonanCancellation, usePermohonanCancellationSlot } from "../use.permohonan";

interface Props {
    requestId: string;
    /** The future active claims of the server (`cancellable_days`). */
    days: readonly PermohonanCancellationClaimDTO[];
    open: boolean;
    onOpenChange: (open: boolean) => void;
}

/**
 * The sheet from the right (DS-F04) for the cancellation request of an approved leave: the future days as checkboxes and a
 * reason. A lost answer locks the days until `Kirim Ulang` (DS-M07). The slot lives here, so mount the sheet while the
 * detail stays mounted.
 */
export function CancellationSheet({ requestId, days, open, onOpenChange }: Props) {
    const write = useFormPermohonanCancellation(usePermohonanCancellationSlot(), requestId);
    // The schema follows the claims on screen: a choice that left the list is an error at `days` (BR17).
    const schema = useMemo(() => cancellationFormSchemaFor(days), [days]);
    const form = useForm<CancellationFormValues>({ resolver: zodResolver(schema), defaultValues: cancellationFormDefaults() });
    const selected = form.watch("days");

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => ({ id: requestId, body: toCancellationCommand(schema.parse(values), days) }),
        onSent: () => {
            form.reset(cancellationFormDefaults());
            onOpenChange(false);
        },
        failedMessage: "Pengajuan pembatalan belum terkirim. Coba lagi.",
        // 422 `DAY_PASSED` and a day that is already released show at the day list.
        unprocessableField: "days",
    });

    const toggle = (key: string, on: boolean) =>
        form.setValue("days", on ? [...selected, key] : selected.filter((item) => item !== key), { shouldDirty: true, shouldValidate: form.formState.isSubmitted });
    const listError = form.formState.errors.days?.message;

    return (
        <Sheet open={open} onOpenChange={onOpenChange}>
            <SheetContent side="right" className="w-full overflow-y-auto sm:max-w-md">
                <SheetHeader>
                    <SheetTitle>Ajukan Pembatalan</SheetTitle>
                    <SheetDescription>Pilih tanggal yang belum lewat. Atasan atau HR akan memutuskan pembatalan ini.</SheetDescription>
                </SheetHeader>
                <Form methods={form} onSubmit={flow.onSubmit} noValidate>
                    <div className="flex flex-col gap-4 px-4">
                        <SubmitFlowNotices flow={flow} />
                        <fieldset disabled={flow.readOnly} className="flex flex-col gap-3">
                            <legend className="block text-[10px] font-extrabold uppercase text-muted-foreground">Tanggal yang dibatalkan</legend>
                            {days.map((claim) => {
                                const key = claimKey(claim);
                                const id = `cancel-${key}`;
                                return (
                                    <div key={key} className="flex items-center gap-2">
                                        <Checkbox id={id} checked={selected.includes(key)} onCheckedChange={(on) => toggle(key, on === true)} />
                                        <Label htmlFor={id}>
                                            {formatDateRange(claim.work_date, claim.work_date)} · {DAY_PART_LABELS[claim.day_part]}
                                        </Label>
                                    </div>
                                );
                            })}
                            {listError ? (
                                <p role="alert" className="text-xs text-destructive">
                                    {listError}
                                </p>
                            ) : null}
                            <TextareaForm control={form.control} name="reason" label="Alasan" rows={3} maxLength={1000} error={form.formState.errors.reason} />
                        </fieldset>
                    </div>
                    <SheetFooter className="flex-row justify-end gap-2">
                        <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={flow.isSaving}>
                            Batal
                        </Button>
                        <Button type="submit" variant="success" disabled={flow.isSaving || flow.lockedByOther}>
                            {flow.isSaving ? "Mengajukan..." : flow.uncertain ? "Kirim Ulang" : "Ajukan Pembatalan"}
                        </Button>
                    </SheetFooter>
                </Form>
            </SheetContent>
        </Sheet>
    );
}
