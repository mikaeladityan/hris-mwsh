import { useState } from "react";
import { useSetAtom } from "jotai";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { errorAtom } from "@/shared/store";
import { StepUpField } from "@/features/me/sessions/components/step-up-field";
import { useStepUp, type StepUpStage } from "@/features/me/sessions/use.step-up";
import { formatActAsTime } from "../act-as-format";
import { useActAsSession } from "../use.act-as-session";

/** An act-as session lasts at most 60 minutes (BR9). */
const SESSION_MAX_MS = 60 * 60 * 1000;

type Props = {
    target: { id: string; email: string; name: string };
    onClose: () => void;
};

/**
 * Confirm "Mulai act-as" (BR11). Mount it only for a chosen target; it is open while mounted.
 * Step-up (design Q4, SP-BR13): the start needs the password within the last 5 minutes. The dialog starts without the field. When the
 * API answers 403 `REAUTH_REQUIRED` (no side effect), the field "Kata Sandi" shows; the next confirm enters the password
 * (`POST /me/reauth`) and repeats the start once.
 */
export function ActAsStartConfirm({ target, onClose }: Props) {
    const { start } = useActAsSession();
    const setError = useSetAtom(errorAtom);
    const stepUp = useStepUp(undefined);
    // Fixed at open, so the text does not change while the dialog shows.
    const [latestEnd] = useState(() => new Date(Date.now() + SESSION_MAX_MS));

    // ConfirmDialog keeps itself open when this throws, so the user can retry.
    const onConfirm = async () => {
        let password: string | null = null;
        if (stepUp.askPassword) {
            if (!(await stepUp.form.trigger())) throw new Error("Kata sandi belum diisi");
            password = stepUp.form.getValues("password");
        }
        let stage: StepUpStage = "reauth";
        try {
            await stepUp.enter(password);
            stage = "action";
            await start(target.id);
        } catch (error) {
            if (!stepUp.handle(error, stage)) {
                setError({ message: error instanceof Error ? error.message : "Act-as gagal dimulai. Coba lagi." });
            }
            throw error;
        }
    };

    return (
        <ConfirmDialog
            open
            onOpenChange={(open) => !open && onClose()}
            title={`Mulai act-as sebagai ${target.name}?`}
            description={`Anda akan bekerja sebagai ${target.name} sampai paling lambat ${formatActAsTime(latestEnd)}. Approval, tanda tangan, dan perubahan profil ${target.name} tidak dapat dilakukan.`}
            confirmLabel="Mulai"
            onConfirm={onConfirm}
        >
            <Form methods={stepUp.form} noValidate onSubmit={(event) => event.preventDefault()} className="flex flex-col gap-4">
                <StepUpField form={stepUp.form} askPassword={stepUp.askPassword} tooMany={stepUp.tooMany} />
            </Form>
        </ConfirmDialog>
    );
}
