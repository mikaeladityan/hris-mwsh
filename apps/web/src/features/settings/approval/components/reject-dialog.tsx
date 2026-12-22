import { useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import type { ResponseSettingsChangeDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { LockedByOtherNotice } from "@/features/settings/components/locked-by-other-notice";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { RejectFormSchema, type RejectFormValues, toRejectBody } from "../approval-form.schema";
import { useActionReject, type DecisionSlot } from "../use.approval";
import { handleDecisionFailure } from "./decision-error";

interface Props {
    change: Pick<ResponseSettingsChangeDTO, "id">;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** Runs once after a rejection that the API accepted. */
    onDecided: () => void;
    /** The decision slot of the page that stays mounted while this dialog hides (FS12). */
    slot: DecisionSlot;
}

/** Dialog "Tolak perubahan?": the note is optional (D9). */
export function RejectDialog({ open, ...props }: Props) {
    return open ? <RejectBody {...props} /> : null;
}

/** Mounts with the open dialog, so every open starts with a fresh form. The slot keeps an uncertain attempt (FS12). */
function RejectBody({ change, onOpenChange, onDecided, slot }: Omit<Props, "open">) {
    const write = useActionReject(slot, change.id);
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const [confirmClose, setConfirmClose] = useState(false);
    const restored = write.attempt?.payload.kind === "reject" ? write.attempt.payload.body : undefined;
    const form = useForm<RejectFormValues>({ resolver: zodResolver(RejectFormSchema), defaultValues: { note: restored?.note ?? "" } });
    const onClose = () => onOpenChange(false);

    // One close flow for Escape, a click outside, "Batal", and the X (DS-M07): never drop the attempt silently.
    const requestClose = () => {
        if (write.isSaving) return;
        if (write.uncertain) setConfirmClose(true);
        else onClose();
    };

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setError({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        if (handleDecisionFailure(error, { qc, toast: (message) => setError({ message, details: [] }), close: onClose })) return;
        if (handleApiFormError(error, form.setError)) return;
        setError({ message: error instanceof Error ? error.message : "Penolakan gagal diproses. Coba lagi.", details: [] });
    };

    const run = async (send: () => Promise<{ sent: boolean }>) => {
        try {
            const result = await send();
            if (!result.sent) return;
            onClose();
            onDecided();
        } catch (error) {
            reportError(error);
        }
    };

    const submit = (values: RejectFormValues) =>
        run(() => write.submit({ kind: "reject", changeId: change.id, body: toRejectBody(values) }));
    const submitForm = form.handleSubmit(submit);
    // An uncertain form resends the stored attempt: the field is read-only and the stored value stays as it is.
    const onSubmit = (event: FormEvent) => {
        if (!write.uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    const blocked = write.isSaving || form.formState.isSubmitting || write.lockedByOther;
    return (
        <>
            <Dialog open onOpenChange={(open) => !open && requestClose()}>
                <DialogContent className="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Tolak perubahan?</DialogTitle>
                    </DialogHeader>
                    <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
                        {write.uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                        {write.lockedByOther && <LockedByOtherNotice />}
                        <fieldset disabled={write.uncertain || write.lockedByOther} className="contents">
                            <TextareaForm name="note" control={form.control} label="Catatan" maxLength={500} rows={3} error={form.formState.errors.note} />
                        </fieldset>
                        <DialogFooter>
                            <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={write.isSaving}>
                                Batal
                            </Button>
                            <Button type="submit" size="sm" variant="destructive" className="font-bold" disabled={blocked}>
                                {write.isSaving ? "Memproses..." : write.uncertain ? "Kirim Ulang" : "Tolak"}
                            </Button>
                        </DialogFooter>
                    </Form>
                </DialogContent>
            </Dialog>
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
