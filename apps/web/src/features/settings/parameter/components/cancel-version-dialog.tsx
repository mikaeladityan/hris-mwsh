import { useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { RequestSettingsVersionCancelSchema } from "@hris/shared/settings/version.schema";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseSettingsVersionDTO } from "@/lib/contract-types";
import { formatCalendarDate } from "@/lib/utils";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { LockedByOtherNotice } from "@/features/settings/components/locked-by-other-notice";
import { CloseUncertainDialog, UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { useActionParameterVersion, type CancelVersionSlot } from "../use.parameter";

const CancelFormSchema = RequestSettingsVersionCancelSchema.omit({ idempotency_key: true });
type CancelFormValues = { reason: string };

interface Props {
    paramKey: string;
    version: ResponseSettingsVersionDTO;
    /** A sensitive entry sends the cancel as a pending change (BR12, BR14). */
    sensitive: boolean;
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** The attempt slot of the page that stays mounted while this dialog hides (FS12). */
    slot: CancelVersionSlot;
}

/** Dialog "Batalkan versi": one required reason. A future version only; the API refuses other states (BR12). */
export function CancelVersionDialog({ open, ...props }: Props) {
    return open ? <CancelVersionBody {...props} /> : null;
}

/** Mounts with the open dialog, so every open starts with a fresh form. The slot keeps an uncertain attempt (FS12). */
function CancelVersionBody({ paramKey, version, sensitive, onOpenChange, slot }: Omit<Props, "open">) {
    const write = useActionParameterVersion(slot, version.id);
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const [confirmClose, setConfirmClose] = useState(false);
    const form = useForm<CancelFormValues>({
        resolver: zodResolver(CancelFormSchema),
        // An attempt of this version in the slot (a reopened dialog) shows its reason again.
        defaultValues: { reason: write.attempt?.payload.body.reason ?? "" },
    });
    const onClose = () => onOpenChange(false);

    // One close flow for Escape, a click outside, "Kembali", and the X (DS-M07): never drop the attempt silently.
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
        if (handleApiFormError(error, form.setError)) return;
        if (error instanceof ApiClientError && error.status === 409) {
            setError({ message: "Versi sudah berubah dan tidak bisa dibatalkan. Muat ulang halaman.", details: [] });
            invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
            onClose();
            return;
        }
        setError({ message: error instanceof Error ? error.message : "Versi gagal dibatalkan. Coba lagi.", details: [] });
    };

    const run = async (send: () => Promise<{ sent: boolean }>) => {
        try {
            const result = await send();
            if (result.sent) onClose();
        } catch (error) {
            reportError(error);
        }
    };

    const submit = (values: CancelFormValues) =>
        run(() => write.submit({ key: paramKey, versionId: version.id, body: { reason: values.reason } }));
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
                        <DialogTitle>{`Batalkan versi mulai ${formatCalendarDate(new Date(version.effective_from))}?`}</DialogTitle>
                        <DialogDescription>
                            {sensitive ? "Pembatalan menunggu persetujuan." : "Versi sebelumnya berlaku lagi tanpa batas akhir."}
                        </DialogDescription>
                    </DialogHeader>
                    <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
                        {write.uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
                        {write.lockedByOther && <LockedByOtherNotice />}
                        <fieldset disabled={write.uncertain || write.lockedByOther} className="contents">
                            <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} rows={3} error={form.formState.errors.reason} />
                        </fieldset>
                        <DialogFooter>
                            <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={write.isSaving}>
                                Kembali
                            </Button>
                            <Button type="submit" size="sm" className="font-bold" disabled={blocked}>
                                {write.isSaving ? "Memproses..." : write.uncertain ? "Kirim Ulang" : sensitive ? "Ajukan Pembatalan" : "Batalkan Versi"}
                            </Button>
                        </DialogFooter>
                    </Form>
                </DialogContent>
            </Dialog>
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
