import type { FormEvent, MutableRefObject, ReactNode } from "react";
import { useSetAtom } from "jotai";
import type { FieldValues, Path, UseFormReturn } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { errorAtom } from "@/shared/store";
import { LockedByOtherNotice } from "@/features/settings/components/locked-by-other-notice";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { reportSettingsWriteError } from "@/features/settings/components/write-error";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { DUPLICATE_CODE_MESSAGE } from "../master-data.labels";
import type { MasterDataCommand, useFormMasterData } from "../use.master-data";

export type MasterDataWrite = ReturnType<typeof useFormMasterData>;

interface Props<TValues extends FieldValues> {
    title: string;
    description: string;
    form: UseFormReturn<TValues>;
    /** The `code` field that the API keeps unique (BR30): a 409 shows there. */
    codeField?: Path<TValues>;
    /** The write hook of the form. Its attempt lives in the slot of the panel that stays mounted (FS12). */
    write: MasterDataWrite;
    /** The command of the valid form values. */
    toCommand: (values: TValues) => MasterDataCommand;
    /** "Tambah" on create, "Simpan" on edit (`ui.md` → Master data panel). */
    submitLabel: string;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
    children: ReactNode;
}

/**
 * The shell that the three master data forms share: header, fields area, footer, the "Buang perubahan?" guard
 * (DS-O05), the uncertain outcome of a save (DS-M07), and the mapping of a failed save (`ui.md` → Forms).
 */
export function MasterDataPanelFrame<TValues extends FieldValues>({
    title, description, form, codeField, write, toCommand, submitLabel, onClose, requestClose, children,
}: Props<TValues>) {
    const setToast = useSetAtom(errorAtom);
    const uncertain = write.uncertain;
    // While the outcome is uncertain or the send runs, every close and every leave asks the DS-M07 question (never "Buang").
    const guard = usePanelGuard({ dirty: form.formState.isDirty, hold: uncertain || write.isSaving, onClose });
    const busy = write.isSaving || form.formState.isSubmitting;

    // Escape, a click outside, the X, and "Batal" all go through the guard: it never drops the attempt silently.
    requestClose.current = () => {
        if (write.isSaving) return;
        guard.requestClose();
    };

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setToast({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        reportSettingsWriteError(error, {
            setFieldError: form.setError,
            setToast,
            fallback: "Data gagal disimpan. Coba lagi.",
            ...(codeField ? { conflictField: { field: codeField, message: DUPLICATE_CODE_MESSAGE } } : {}),
        });
    };

    const run = async (send: () => Promise<{ sent: boolean }>) => {
        try {
            const result = await send();
            if (result.sent) onClose();
        } catch (error) {
            reportError(error);
        }
    };

    const submitForm = form.handleSubmit((values) => run(() => write.submit(toCommand(values))));
    // An uncertain form resends the stored attempt: the fields are read-only and the stored values stay as they are.
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{title}</SheetTitle>
                <SheetDescription>{description}</SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                    {write.lockedByOther && <LockedByOtherNotice />}
                    <fieldset disabled={uncertain || write.lockedByOther} className="flex flex-col gap-4">
                        {children}
                    </fieldset>
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={() => requestClose.current()} disabled={busy}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={busy || write.lockedByOther}>
                        {busy ? "Menyimpan..." : uncertain ? "Kirim Ulang" : submitLabel}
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
