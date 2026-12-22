import { useState } from "react";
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
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { CloseUncertainDialog, UncertainOutcomeNotice, useUncertainWrite } from "@/features/settings/components/uncertain-outcome";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { RejectFormSchema, type RejectFormValues, toRejectBody } from "../approval-form.schema";
import { useActionApproval } from "../use.approval";
import { handleDecisionFailure } from "./decision-error";

interface Props {
    change: Pick<ResponseSettingsChangeDTO, "id">;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** Runs once after a rejection that the API accepted. */
    onDecided: () => void;
}

/** Dialog "Tolak perubahan?": the note is optional (D9). */
export function RejectDialog({ change, open, onOpenChange, onDecided }: Props) {
    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-md">
                <RejectForm change={change} onClose={() => onOpenChange(false)} onDecided={onDecided} />
            </DialogContent>
        </Dialog>
    );
}

/** Mounts with the dialog content, so every open starts with an empty note and a new idempotency key (FS10). */
function RejectForm({ change, onClose, onDecided }: Pick<Props, "change" | "onDecided"> & { onClose: () => void }) {
    const { reject } = useActionApproval();
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const write = useUncertainWrite<RejectFormValues>();
    const [confirmClose, setConfirmClose] = useState(false);
    const form = useForm<RejectFormValues>({ resolver: zodResolver(RejectFormSchema), defaultValues: { note: "" } });

    const send = (values: RejectFormValues) => reject.mutateAsync({ changeId: change.id, body: toRejectBody(values) });

    const submit = async (values: RejectFormValues) => {
        try {
            const outcome = await write.attempt(values, send);
            if (outcome.uncertain) return;
            onClose();
            onDecided();
        } catch (error) {
            if (handleDecisionFailure(error, { qc, toast: (message) => setError({ message, details: [] }), close: onClose })) return;
            if (handleApiFormError(error, form.setError)) return;
            setError({ message: error instanceof Error ? error.message : "Penolakan gagal diproses. Coba lagi.", details: [] });
        }
    };

    const refresh = () => invalidateKeys(qc, [SETTINGS_KEYS.approval]);
    const pending = reject.isPending || form.formState.isSubmitting;
    const requestClose = () => (write.isUncertain ? setConfirmClose(true) : onClose());

    return (
        <>
            <DialogHeader>
                <DialogTitle>Tolak perubahan?</DialogTitle>
            </DialogHeader>
            <Form methods={form} noValidate onSubmit={form.handleSubmit(submit)} className="flex flex-col gap-4">
                {write.isUncertain && <UncertainOutcomeNotice onCheck={refresh} />}
                <fieldset disabled={write.isUncertain} className="contents">
                    <TextareaForm name="note" control={form.control} label="Catatan" maxLength={500} rows={3} error={form.formState.errors.note} />
                </fieldset>
                <DialogFooter>
                    <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" size="sm" variant="destructive" className="font-bold" disabled={pending}>
                        {pending ? "Memproses..." : write.isUncertain ? "Kirim Ulang" : "Tolak"}
                    </Button>
                </DialogFooter>
            </Form>
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
