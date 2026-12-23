import { useRef, useState } from "react";
import { useSetAtom } from "jotai";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseMeSessionDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { errorAtom, notificationAtom } from "@/shared/store";
import { useStepUp, type StepUpStage } from "../use.step-up";
import { useActionMeSessionEnd, useActionMeSessionEndOthers } from "../use.sessions";
import { StepUpField } from "./step-up-field";

/** What the dialog ends: one other session, or every other session (the count comes from the list). */
export type EndTarget = { kind: "one"; session: ResponseMeSessionDTO } | { kind: "others"; count: number };

export const ALREADY_ENDED_TEXT = "Sesi sudah berakhir";

type Props = {
  target: EndTarget;
  /** `step_up_valid_until` of the list answer: the field shows only when it is null or past (SP-BR9). */
  stepUpValidUntil: string | null;
  onClose: () => void;
};

const copyOf = (target: EndTarget) =>
  target.kind === "one"
    ? {
        title: "Akhiri sesi ini?",
        description: `Perangkat "${target.session.device_label}" akan keluar dan perlu masuk lagi. Tindakan ini tidak dapat dibatalkan.`,
        confirm: "Akhiri Sesi",
      }
    : {
        title: "Akhiri semua sesi lain?",
        description: `${target.count} perangkat lain akan keluar dan perlu masuk lagi. Perangkat ini tetap masuk.`,
        confirm: "Akhiri Semua Sesi Lain",
      };

/**
 * Confirm dialog of "Akhiri Sesi" and "Akhiri Semua Sesi Lain" (ui.md → Dialog). The parent mounts it only while it is open,
 * so every open starts with an empty form. Step-up (`useStepUp`): the password entry runs first, then the end call. A repeat
 * of an end is safe, so a lost answer offers "Kirim Ulang" (DS-M07).
 */
export function EndSessionsDialog({ target, stepUpValidUntil, onClose }: Props) {
  const copy = copyOf(target);
  const setError = useSetAtom(errorAtom);
  const setNotice = useSetAtom(notificationAtom);
  const stepUp = useStepUp(stepUpValidUntil);
  const endOne = useActionMeSessionEnd();
  const endOthers = useActionMeSessionEndOthers();

  const [uncertain, setUncertain] = useState(false);
  const [busy, setBusy] = useState(false);
  // The password of the attempt in flight: a resend after a lost reauth answer sends the same value.
  const attemptPassword = useRef<string | null>(null);

  const send = async () => {
    if (target.kind === "one") {
      await endOne.mutateAsync(target.session.id);
      return "Sesi diakhiri";
    }
    const { ended } = await endOthers.mutateAsync();
    return `${ended} sesi diakhiri`;
  };

  const run = async (password: string | null) => {
    setUncertain(false);
    setBusy(true);
    attemptPassword.current = password;
    let stage: StepUpStage = "reauth";
    try {
      await stepUp.enter(password);
      stage = "action";
      const message = await send();
      setNotice({ title: "Akhiri Sesi", message });
      onClose();
    } catch (error) {
      report(error, stage);
    } finally {
      setBusy(false);
    }
  };

  const report = (error: unknown, stage: StepUpStage) => {
    if (stepUp.handle(error, stage)) return;
    if (stage === "action" && error instanceof ApiClientError && error.status === 404 && target.kind === "one") {
      setNotice({ title: "Akhiri Sesi", message: ALREADY_ENDED_TEXT });
      onClose();
      return;
    }
    if (classifyMutationOutcome(error) === "uncertain") {
      setUncertain(true);
      return;
    }
    setError({ message: "Sesi belum bisa diakhiri. Coba lagi. Jika tetap gagal, hubungi administrator.", details: [] });
  };

  const onSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    if (uncertain) return run(attemptPassword.current);
    if (!stepUp.askPassword) return run(null);
    return stepUp.form.handleSubmit((values) => run(values.password))(event);
  };

  const footerLabel = busy ? "Memproses..." : uncertain ? "Kirim Ulang" : copy.confirm;

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{copy.title}</DialogTitle>
          <DialogDescription>{copy.description}</DialogDescription>
        </DialogHeader>
        <Form methods={stepUp.form} noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
          {uncertain && (
            <Alert variant="warning">
              <AlertTitle>Status belum pasti</AlertTitle>
              <AlertDescription>
                Belum diketahui apakah sesi sudah berakhir. Kirim ulang untuk memastikan. Mengirim ulang aman.
              </AlertDescription>
            </Alert>
          )}
          <StepUpField form={stepUp.form} askPassword={stepUp.askPassword && !uncertain} tooMany={stepUp.tooMany} />
          <DialogFooter>
            <Button type="button" variant="outline" size="sm" onClick={onClose} disabled={busy}>
              Batal
            </Button>
            <Button type="submit" variant="destructive" size="sm" className="font-bold" disabled={busy}>
              {footerLabel}
            </Button>
          </DialogFooter>
        </Form>
      </DialogContent>
    </Dialog>
  );
}
