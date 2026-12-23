import { useRef, type MutableRefObject } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { Form } from "@/components/ui/form/main";
import { SelectForm, type Option } from "@/components/ui/form/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { CloseUncertainDialog } from "@/features/settings/components/uncertain-outcome";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import { assignmentFormDefaults, AssignmentFormSchema, toAssignmentCreateCommand, type AssignmentFormValues } from "../assignment-form.values";
import { TARGET_LEVEL_LABELS } from "../schedule.labels";
import { useSchedulePatterns } from "../use.schedule";
import { useFormScheduleAssignmentCreate, useScheduleAssignmentCreateSlot, type ScheduleAssignmentCreateSlot } from "../use.schedule-form";
import { AssignmentTargetField } from "./assignment-target-field";

const SAVE_FAILED_MESSAGE = "Penetapan belum tersimpan. Coba lagi.";
const FORBIDDEN_MESSAGE = "Anda tidak punya izin membuat penetapan untuk perusahaan ini.";
const LEVEL_OPTIONS: Option[] = Object.entries(TARGET_LEVEL_LABELS).map(([value, label]) => ({ value, label }));

interface Props {
    open: boolean;
    onClose: () => void;
}

/**
 * Side panel "Tambah Penetapan" (schedule/ui.md → Penetapan Pola; DS-F04: five fields, one group). The attempt slot lives
 * here: this component stays mounted while the sheet closes, so a lost answer survives a close (FS12). The form mounts per open.
 */
export function AssignmentPanel({ open, onClose }: Props) {
    // The form owns the dirty state (DS-O05): the X button and the overlay ask it before they close.
    const requestClose = useRef<() => void>(onClose);
    const slot = useScheduleAssignmentCreateSlot();
    return (
        <Sheet open={open} onOpenChange={(next) => (next ? undefined : requestClose.current())}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-lg">
                {open && <PanelBody slot={slot} onClose={onClose} requestClose={requestClose} />}
            </SheetContent>
        </Sheet>
    );
}

interface BodyProps {
    slot: ScheduleAssignmentCreateSlot;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
}

function PanelBody({ slot, onClose, requestClose }: BodyProps) {
    const write = useFormScheduleAssignmentCreate(slot);
    // Only active patterns can be assigned. The lookup needs `schedule:read`, which every viewer of this screen holds.
    const patterns = useSchedulePatterns({ page: 1, take: 100, active: true });
    const form = useForm<AssignmentFormValues>({ resolver: zodResolver(AssignmentFormSchema), defaultValues: assignmentFormDefaults() });
    const { control, formState, setValue, watch } = form;
    const level = watch("target_level");

    const flow = useSubmitFlow({
        form,
        write,
        toCommand: toAssignmentCreateCommand,
        onSent: onClose,
        failedMessage: SAVE_FAILED_MESSAGE,
        forbiddenMessage: FORBIDDEN_MESSAGE,
        // 409 ASSIGNMENT_OVERLAP and 422 START_BEGUN carry no field path: both show at the start date (ui.md → Forms).
        conflictField: "valid_from",
        unprocessableField: "valid_from",
    });
    // While the outcome is uncertain or the send runs, every close asks the DS-M07 question (never "Buang").
    const guard = usePanelGuard({ dirty: formState.isDirty, hold: flow.uncertain || flow.isSaving, onClose });
    requestClose.current = () => {
        if (flow.isSaving) return;
        guard.requestClose();
    };

    const patternOptions: Option[] = (patterns.data?.items ?? []).map((item) => ({ value: item.id, label: item.name, description: item.company.name }));

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">Tambah Penetapan</SheetTitle>
                <SheetDescription>Tetapkan satu pola kerja ke satu target. Penetapan lama dari target yang sama berakhir saat penetapan ini mulai.</SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    <SubmitFlowNotices flow={flow} />
                    <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
                        <SelectForm
                            control={control}
                            name="pattern_id"
                            label="Pola"
                            placeholder="Pilih pola kerja"
                            options={patternOptions}
                            isLoading={patterns.isLoading}
                            canSearching
                            required
                            error={formState.errors.pattern_id}
                        />
                        <SelectForm
                            control={control}
                            name="target_level"
                            label="Level"
                            options={LEVEL_OPTIONS}
                            required
                            // A target of another level is not valid for this one.
                            onValueChange={() => setValue("target_id", "", { shouldDirty: true })}
                            error={formState.errors.target_level}
                        />
                        <AssignmentTargetField level={level} />
                        <DatePickerForm control={control} name="valid_from" label="Berlaku Mulai" required error={formState.errors.valid_from} />
                        <DatePickerForm control={control} name="valid_until" label="Berlaku Sampai" clearable error={formState.errors.valid_until} />
                    </fieldset>
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={() => requestClose.current()} disabled={flow.isSaving}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={flow.isSaving || flow.lockedByOther}>
                        {flow.submitLabel}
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
