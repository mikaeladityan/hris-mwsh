import { useState } from "react";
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
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { CloseUncertainDialog, UncertainOutcomeNotice, useUncertainWrite } from "@/features/settings/components/uncertain-outcome";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { formatScope } from "@/features/settings/parameter/parameter.labels";
import { ApproveFormSchema, type ApproveFormValues, toApproveBody } from "../approval-form.schema";
import { useActionApproval } from "../use.approval";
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
}

/** Dialog "Setujui perubahan?": the checker enters the password again (BR16). */
export function ApproveDialog({ change, open, onOpenChange, onDecided }: Props) {
    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-md">
                <ApproveForm change={change} onClose={() => onOpenChange(false)} onDecided={onDecided} />
            </DialogContent>
        </Dialog>
    );
}

/** Mounts with the dialog content, so every open starts with empty fields and a new idempotency key (FS10). */
function ApproveForm({ change, onClose, onDecided }: Pick<Props, "change" | "onDecided"> & { onClose: () => void }) {
    const { approve } = useActionApproval();
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const write = useUncertainWrite<ApproveFormValues>();
    const [confirmClose, setConfirmClose] = useState(false);
    const form = useForm<ApproveFormValues>({ resolver: zodResolver(ApproveFormSchema), defaultValues: { password: "", note: "" } });

    const send = (values: ApproveFormValues) => approve.mutateAsync({ changeId: change.id, body: toApproveBody(values) });

    const reportError = (error: unknown) => {
        if (error instanceof ApiClientError && (error.status === 401 || error.status === 429)) {
            form.setError("password", { type: "server", message: error.status === 401 ? WRONG_PASSWORD_MESSAGE : TOO_MANY_ATTEMPTS_MESSAGE });
            return;
        }
        if (handleDecisionFailure(error, { qc, toast: (message) => setError({ message, details: [] }), close: onClose })) return;
        if (handleApiFormError(error, form.setError)) return;
        setError({ message: error instanceof Error ? error.message : "Persetujuan gagal diproses. Coba lagi.", details: [] });
    };

    const submit = async (values: ApproveFormValues) => {
        try {
            const outcome = await write.attempt(values, send);
            if (outcome.uncertain) return;
            onClose();
            onDecided();
        } catch (error) {
            reportError(error);
        }
    };

    const refresh = () => invalidateKeys(qc, [SETTINGS_KEYS.approval]);
    const pending = approve.isPending || form.formState.isSubmitting;
    const requestClose = () => (write.isUncertain ? setConfirmClose(true) : onClose());

    return (
        <>
            <DialogHeader>
                <DialogTitle>Setujui perubahan?</DialogTitle>
                <DialogDescription>
                    {`${change.target_key} berlaku mulai ${formatCalendarDate(new Date(change.effective_from))} untuk ${formatScope(change.scope)}. Masukkan password Anda untuk menyetujui.`}
                </DialogDescription>
            </DialogHeader>
            <Form methods={form} noValidate onSubmit={form.handleSubmit(submit)} className="flex flex-col gap-4">
                {write.isUncertain && <UncertainOutcomeNotice onCheck={refresh} />}
                <fieldset disabled={write.isUncertain} className="flex flex-col gap-4">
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
                    <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" size="sm" className="font-bold" disabled={pending}>
                        {pending ? "Memproses..." : write.isUncertain ? "Kirim Ulang" : "Setujui"}
                    </Button>
                </DialogFooter>
            </Form>
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
