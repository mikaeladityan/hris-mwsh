import { useMemo } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { TextareaForm } from "@/components/ui/form/text.area";
import { SubmitFlowNotices } from "@/components/ui/submit-flow-notices";
import { useSubmitFlow } from "@/hooks/use-submit-flow";
import type { ResponseOvertimeRealizationDTO } from "@/lib/contract-types";
import { guardWrite, verifyConflict, verifyConflictNeedsReload } from "../overtime-conflict";
import { toVerifyBody, verifyFormDefaults, verifyFormSchema, type VerifyFormValues } from "../overtime-verify.values";
import { useFormOvertimeVerification, useOvertimeVerificationSlot, type OvertimeVerificationPayload } from "../use.overtime";

const SAVE_FAILED_MESSAGE = "Verifikasi belum tersimpan. Periksa jaringan lalu coba lagi.";

interface Props {
    realization: ResponseOvertimeRealizationDTO;
    /** Loads the realization again after a 409 `STALE_VERSION`. */
    reload: () => void;
    onBack: () => void;
}

/**
 * The one decision form of the verification page (overtime ui.md → Verification; BR8, AC26): `Menit Terverifikasi` and `Alasan`.
 * HR may only lower the value, so the field has a maximum. The form sends the `revision_no` that it loaded. Mount it with the
 * revision as the key, so a saved verification resets the form. A lost answer shows `Kirim Ulang` with the same key (FS12).
 */
export function OvertimeVerifyForm({ realization, reload, onBack }: Props) {
    const write = guardWrite(useFormOvertimeVerification(useOvertimeVerificationSlot(), realization.id), {
        remap: verifyConflict,
        needsReload: verifyConflictNeedsReload,
        reload,
    });
    const schema = useMemo(() => verifyFormSchema(realization.proposed_minutes, realization.revision_no), [realization.proposed_minutes, realization.revision_no]);
    const form = useForm<VerifyFormValues>({ resolver: zodResolver(schema), defaultValues: verifyFormDefaults(realization) });
    const flow = useSubmitFlow<VerifyFormValues, OvertimeVerificationPayload, ResponseOvertimeRealizationDTO>({
        form,
        write,
        toCommand: (values) => ({ id: realization.id, body: toVerifyBody(values, realization.revision_no) }),
        onSent: () => undefined,
        failedMessage: SAVE_FAILED_MESSAGE,
        unprocessableField: "reason",
    });

    return (
        <Form methods={form} noValidate onSubmit={flow.onSubmit} className="flex flex-col gap-4 rounded-md border border-border p-4">
            <h2 className="text-sm font-bold">Verifikasi</h2>
            <SubmitFlowNotices flow={flow} />
            <fieldset disabled={flow.readOnly} className="flex flex-col gap-4">
                <InputForm
                    name="verified_minutes"
                    control={form.control}
                    label="Menit Terverifikasi"
                    inputMode="numeric"
                    required
                    suffix={<span className="text-xs text-muted-foreground">maks. {realization.proposed_minutes}</span>}
                    error={form.formState.errors.verified_minutes}
                />
                <TextareaForm
                    name="reason"
                    control={form.control}
                    label="Alasan"
                    placeholder={
                        realization.revision_no > 0 ? "Alasan koreksi (10 sampai 1.000 karakter)" : "Wajib bila menit berbeda dari usulan (10 sampai 1.000 karakter)"
                    }
                    rows={3}
                    maxLength={1000}
                    error={form.formState.errors.reason}
                />
            </fieldset>
            <div className="flex flex-wrap justify-end gap-2">
                <Button type="button" variant="outline" onClick={onBack} disabled={flow.isSaving}>
                    Kembali
                </Button>
                <Button type="submit" disabled={flow.isSaving || flow.lockedByOther}>
                    {flow.isSaving ? "Menyimpan..." : flow.uncertain ? "Kirim Ulang" : "Simpan Verifikasi"}
                </Button>
            </div>
        </Form>
    );
}
