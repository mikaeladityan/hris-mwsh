import { useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { TextareaForm } from "@/components/ui/form/text.area";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseSettingsChangeDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { LockedByOtherNotice } from "@/features/settings/components/locked-by-other-notice";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { formatScope } from "@/features/settings/parameter/parameter.labels";
import { ApproveFormSchema, type ApproveFormValues, toApproveBody } from "../approval-form.schema";
import { useActionApprove, type DecisionSlot } from "../use.approval";
import { handleDecisionFailure } from "./decision-error";

export const WRONG_PASSWORD_MESSAGE = "Password salah. Masukkan password yang benar.";
export const TOO_MANY_ATTEMPTS_MESSAGE = "Terlalu banyak percobaan. Coba lagi nanti.";

type DecidedChange = Pick<ResponseSettingsChangeDTO, "id" | "target_key" | "effective_from" | "scope">;

interface Props {
    change: DecidedChange;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** Runs once after an approval that the API accepted. */
    onDecided: () => void;
    /** The decision slot of the page that stays mounted while this dialog hides (FS12). */
    slot: DecisionSlot;
}

/** Dialog "Setujui perubahan?": the checker enters the password again (BR16). */
export function ApproveDialog({ open, ...props }: Props) {
    return open ? <ApproveBody {...props} /> : null;
}

/** Mounts with the open dialog, so every open starts with a fresh form. The slot keeps an uncertain attempt (FS12). */
function ApproveBody({ change, onOpenChange, onDecided, slot }: Omit<Props, "open">) {
    const write = useActionApprove(slot, change.id);
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const [confirmClose, setConfirmClose] = useState(false);
    const restored = write.attempt?.payload.kind === "approve" ? write.attempt.payload.body : undefined;
    const form = useForm<ApproveFormValues>({
        resolver: zodResolver(ApproveFormSchema),
        defaultValues: { password: restored?.password ?? "", note: restored?.note ?? "" },
    });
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
        if (error instanceof ApiClientError && (error.status === 401 || error.status === 429)) {
            form.setError("password", { type: "server", message: error.status === 401 ? WRONG_PASSWORD_MESSAGE : TOO_MANY_ATTEMPTS_MESSAGE });
            return;
        }
        if (handleDecisionFailure(error, { qc, toast: (message) => setError({ message, details: [] }), close: onClose })) return;
        if (handleApiFormError(error, form.setError)) return;
        setError({ message: error instanceof Error ? error.message : "Persetujuan gagal diproses. Coba lagi.", details: [] });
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

    const submit = (values: ApproveFormValues) =>
        run(() => write.submit({ kind: "approve", changeId: change.id, body: toApproveBody(values) }));
    const submitForm = form.handleSubmit(submit);
    // An uncertain form resends the stored attempt: the fields are read-only and the stored values stay as they are.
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
                        <DialogTitle>Setujui perubahan?</DialogTitle>
                        <DialogDescription>
                            {`${change.target_key} berlaku mulai ${formatCalendarDate(new Date(change.effective_from))} untuk ${formatScope(change.scope)}. Masukkan password Anda untuk menyetujui.`}
                        </DialogDescription>
                    </DialogHeader>
                    <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
                        {write.uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                        {write.lockedByOther && <LockedByOtherNotice />}
                        <fieldset disabled={write.uncertain || write.lockedByOther} className="flex flex-col gap-4">
                            <InputForm
                                name="password"
                                control={form.control}
                                label="Password"
                                type="password"
                                autoComplete="current-password"
                                required
                                error={form.formState.errors.password}
                            />
                            <TextareaForm name="note" control={form.control} label="Catatan" maxLength={500} rows={3} error={form.formState.errors.note} />
                        </fieldset>
                        <DialogFooter>
                            <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={write.isSaving}>
                                Batal
                            </Button>
                            <Button type="submit" size="sm" className="font-bold" disabled={blocked}>
                                {write.isSaving ? "Memproses..." : write.uncertain ? "Kirim Ulang" : "Setujui"}
                            </Button>
                        </DialogFooter>
                    </Form>
                </DialogContent>
            </Dialog>
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
