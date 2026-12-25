import { useRef, type MutableRefObject } from "react";
import { Controller, useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { CloseUncertainDialog } from "@/features/settings/components/uncertain-outcome";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { LeaveBucketDTO } from "@/lib/contract-types";
import { adjustFormDefaults, AdjustFormSchema, toAdjustCommand, type AdjustFormValues } from "../adjust-form.values";
import { BUCKET_LABELS } from "../leave.labels";
import { useFormLeaveAdjustment, useLeaveAdjustmentSlot, type LeaveAdjustmentSlot } from "../use.leave";

const SAVE_FAILED_MESSAGE = "Penyesuaian belum tersimpan. Coba lagi.";
// A 403 is the own balance (BR15, AC19). The API text wins when it has one.
const OWN_BALANCE_MESSAGE = "Kamu tidak dapat menyesuaikan saldo sendiri.";
const BUCKETS = Object.keys(BUCKET_LABELS) as LeaveBucketDTO[];

interface Props {
    open: boolean;
    employeeId: string;
    onClose: () => void;
}

/**
 * Side panel `Sesuaikan Saldo` (leave ui.md → Balance detail; DS-F04: three fields). The attempt slot lives here: this
 * component stays mounted while the sheet closes, so a lost answer survives a close (FS12). The form mounts per open.
 */
export function LeaveAdjustPanel({ open, employeeId, onClose }: Props) {
    // The form owns the dirty state (DS-O05): the X button and the overlay ask it before they close.
    const requestClose = useRef<() => void>(onClose);
    const slot = useLeaveAdjustmentSlot();
    return (
        <Sheet open={open} onOpenChange={(next) => (next ? undefined : requestClose.current())}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-lg">
                {open && <PanelBody slot={slot} employeeId={employeeId} onClose={onClose} requestClose={requestClose} />}
            </SheetContent>
        </Sheet>
    );
}

interface BodyProps {
    slot: LeaveAdjustmentSlot;
    employeeId: string;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

function PanelBody({ slot, employeeId, onClose, requestClose }: BodyProps) {
    const write = useFormLeaveAdjustment(slot);
    const form = useForm<AdjustFormValues>({ resolver: zodResolver(AdjustFormSchema), defaultValues: adjustFormDefaults() });
    const { control, formState } = form;

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: (values) => ({ employeeId, body: toAdjustCommand(values) }),
        onSent: onClose,
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: OWN_BALANCE_MESSAGE,
        // 422 `balance below 0` carries no field path: it shows at the days field (ui.md → Forms).
        unprocessableField: "days",
    });
    // While the outcome is uncertain or the send runs, every close asks the DS-M07 question (never "Buang").
    const guard = usePanelGuard({ dirty: formState.isDirty, hold: flow.uncertain || flow.isSaving, onClose });
    requestClose.current = () => {
        if (flow.isSaving) return;
        guard.requestClose();
    };

    const submitLabel = flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Simpan Penyesuaian";

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">Sesuaikan Saldo</SheetTitle>
                <SheetDescription>
                    Tambah atau kurangi saldo dengan satu alasan. Isi hari dengan tanda minus untuk mengurangi.
                </SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    <SubmitFlowNotices flow={flow} />
                    <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
                        <div className="flex flex-col gap-1.5">
                            <span id="adjust-bucket-label" className="block text-[10px] font-extrabold uppercase text-muted-foreground">
                                Jenis Saldo
                            </span>
                            <Controller
                                control={control}
                                name="bucket"
                                render={({ field, fieldState }) => (
                                    <>
                                        <RadioGroup
                                            aria-labelledby="adjust-bucket-label"
                                            aria-invalid={fieldState.error ? true : undefined}
                                            aria-describedby={fieldState.error ? "adjust-bucket-error" : undefined}
                                            value={field.value}
                                            onValueChange={field.onChange}
                                            className="gap-2"
                                        >
                                            {BUCKETS.map((bucket) => (
                                                <div key={bucket} className="flex items-center gap-2">
                                                    <RadioGroupItem id={`adjust-bucket-${bucket}`} value={bucket} />
                                                    <Label htmlFor={`adjust-bucket-${bucket}`} className="text-sm font-medium">
                                                        {BUCKET_LABELS[bucket]}
                                                    </Label>
                                                </div>
                                            ))}
                                        </RadioGroup>
                                        {fieldState.error?.message && (
                                            <p id="adjust-bucket-error" className="text-destructive text-xs">
                                                {fieldState.error.message}
                                            </p>
                                        )}
                                    </>
                                )}
                            />
                        </div>
                        <InputForm
                            control={control}
                            name="days"
                            label="Jumlah Hari"
                            inputMode="decimal"
                            placeholder="Contoh: 1,5 atau -2"
                            numberAsString
                            required
                            error={formState.errors.days}
                        />
                        <TextareaForm control={control} name="reason" label="Alasan" rows={4} maxLength={1000} required error={formState.errors.reason} />
                    </fieldset>
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={() => requestClose.current()} disabled={flow.isSaving}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={flow.isSaving || flow.lockedByOther}>
                        {submitLabel}
                    </Button>
                </SheetFooter>
            </Form>
            <DiscardDialog state={guard.discard} />
            <DiscardDialog state={guard.leave} />
            <CloseUncertainDialog open={guard.hold.open} onOpenChange={guard.hold.onOpenChange} onClose={guard.hold.onConfirm} />
            <CloseUncertainDialog open={guard.leaveHold.open} onOpenChange={guard.leaveHold.onOpenChange} onClose={guard.leaveHold.onConfirm} />
        </>
    );
}

function DiscardDialog({ state }: { state: { open: boolean; onOpenChange: (open: boolean) => void; onConfirm: () => void } }) {
    return (
        <ConfirmDialog
            open={state.open}
            onOpenChange={state.onOpenChange}
            title="Buang perubahan?"
            description="Perubahan yang belum disimpan akan hilang."
            confirmLabel="Buang"
            onConfirm={state.onConfirm}
        />
    );
}
