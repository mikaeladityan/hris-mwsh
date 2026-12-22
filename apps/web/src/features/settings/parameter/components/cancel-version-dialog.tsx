import { useState } from "react";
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
import { CloseUncertainDialog, UncertainOutcomeNotice, useUncertainWrite } from "@/features/settings/components/uncertain-outcome";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { useActionParameterVersion } from "../use.parameter";

const CancelFormSchema = RequestSettingsVersionCancelSchema.omit({ idempotency_key: true });
type CancelFormValues = { reason: string };

interface Props {
    paramKey: string;
    version: ResponseSettingsVersionDTO;
    /** A sensitive entry sends the cancel as a pending change (BR12, BR14). */
    sensitive: boolean;
    open: boolean;
    onOpenChange: (open: boolean) => void;
}

/** Dialog "Batalkan versi": one required reason. A future version only; the API refuses other states (BR12). */
export function CancelVersionDialog({ paramKey, version, sensitive, open, onOpenChange }: Props) {
    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-md">
                <CancelVersionForm paramKey={paramKey} version={version} sensitive={sensitive} onClose={() => onOpenChange(false)} />
            </DialogContent>
        </Dialog>
    );
}

/** Mounts with the dialog content, so every open starts with an empty form and a new idempotency key (FS10). */
function CancelVersionForm({ paramKey, version, sensitive, onClose }: Omit<Props, "open" | "onOpenChange"> & { onClose: () => void }) {
    const { cancel } = useActionParameterVersion();
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const write = useUncertainWrite<CancelFormValues>();
    const [confirmClose, setConfirmClose] = useState(false);
    const form = useForm<CancelFormValues>({ resolver: zodResolver(CancelFormSchema), defaultValues: { reason: "" } });

    const send = (values: CancelFormValues) =>
        cancel.mutateAsync({ key: paramKey, versionId: version.id, body: { reason: values.reason } });

    const submit = async (values: CancelFormValues) => {
        try {
            const outcome = await write.attempt(values, send);
            if (!outcome.uncertain) onClose();
        } catch (error) {
            if (handleApiFormError(error, form.setError)) return;
            if (error instanceof ApiClientError && error.status === 409) {
                setError({ message: "Versi sudah berubah dan tidak bisa dibatalkan. Muat ulang halaman.", details: [] });
                invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
                onClose();
                return;
            }
            setError({ message: error instanceof Error ? error.message : "Versi gagal dibatalkan. Coba lagi.", details: [] });
        }
    };

    const refresh = () => invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
    const pending = cancel.isPending || form.formState.isSubmitting;
    const requestClose = () => (write.isUncertain ? setConfirmClose(true) : onClose());

    return (
        <>
            <DialogHeader>
                <DialogTitle>{`Batalkan versi mulai ${formatCalendarDate(new Date(version.effective_from))}?`}</DialogTitle>
                <DialogDescription>
                    {sensitive ? "Pembatalan menunggu persetujuan." : "Versi sebelumnya berlaku lagi tanpa batas akhir."}
                </DialogDescription>
            </DialogHeader>
            <Form methods={form} noValidate onSubmit={form.handleSubmit(submit)} className="flex flex-col gap-4">
                {write.isUncertain && <UncertainOutcomeNotice onCheck={refresh} />}
                <fieldset disabled={write.isUncertain} className="contents">
                    <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} rows={3} error={form.formState.errors.reason} />
                </fieldset>
                <DialogFooter>
                    <Button type="button" variant="outline" size="sm" onClick={requestClose} disabled={pending}>
                        Kembali
                    </Button>
                    <Button type="submit" size="sm" className="font-bold" disabled={pending}>
                        {pending ? "Memproses..." : write.isUncertain ? "Kirim Ulang" : sensitive ? "Ajukan Pembatalan" : "Batalkan Versi"}
                    </Button>
                </DialogFooter>
            </Form>
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}
