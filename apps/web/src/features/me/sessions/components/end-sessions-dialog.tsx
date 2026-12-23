import { useRef, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { RequestMeReauthSchema, toRequestMeReauth, type RequestMeReauthFormValues } from "@hris/shared/me/me.schema";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseMeSessionDTO } from "@/lib/contract-types";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom, notificationAtom } from "@/shared/store";
import { isReauthRequired } from "../sessions.reauth";
import { needsStepUp } from "../sessions.format";
import { useActionMeSessionEnd, useActionMeSessionEndOthers, useFormMeReauth } from "../use.sessions";

/** What the dialog ends: one other session, or every other session (the count comes from the list). */
export type EndTarget = { kind: "one"; session: ResponseMeSessionDTO } | { kind: "others"; count: number };

export const WRONG_PASSWORD_TEXT = "Kata sandi salah.";
export const TOO_MANY_ATTEMPTS_TEXT = "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.";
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
 * so every open starts with an empty form. Step-up: the password entry runs first (`POST /me/reauth`), then the end call. A repeat
 * of an end is safe, so a lost answer offers "Kirim Ulang" (DS-M07).
 */
export function EndSessionsDialog({ target, stepUpValidUntil, onClose }: Props) {
  const copy = copyOf(target);
  const setError = useSetAtom(errorAtom);
  const setNotice = useSetAtom(notificationAtom);
  const reauth = useFormMeReauth();
  const endOne = useActionMeSessionEnd();
  const endOthers = useActionMeSessionEndOthers();

  // The field state is fixed when the dialog opens; a 403 `REAUTH_REQUIRED` opens it later.
  const [askPassword, setAskPassword] = useState(() => needsStepUp(stepUpValidUntil, new Date()));
  const [tooMany, setTooMany] = useState(false);
  const [uncertain, setUncertain] = useState(false);
  const [busy, setBusy] = useState(false);
  // A resend skips the password entry that the API accepted already.
  const reauthDone = useRef(false);
  // The password of the attempt in flight: a resend after a lost reauth answer sends the same value.
  const attemptPassword = useRef<string | null>(null);

  const form = useForm<RequestMeReauthFormValues>({
    resolver: zodResolver(RequestMeReauthSchema),
    defaultValues: { password: "" },
  });

  const send = async () => {
    if (target.kind === "one") {
      await endOne.mutateAsync(target.session.id);
      return "Sesi diakhiri";
    }
    const { ended } = await endOthers.mutateAsync();
    return `${ended} sesi diakhiri`;
  };

  const run = async (password: string | null) => {
    setTooMany(false);
    setUncertain(false);
    setBusy(true);
    attemptPassword.current = password;
    let stage: "reauth" | "end" = "reauth";
    try {
      if (password !== null && !reauthDone.current) {
        await reauth.mutateAsync(toRequestMeReauth({ password }));
        reauthDone.current = true;
      }
      stage = "end";
      const message = await send();
      setNotice({ title: "Akhiri Sesi", message });
      onClose();
    } catch (error) {
      report(error, stage);
    } finally {
      setBusy(false);
    }
  };

  const report = (error: unknown, stage: "reauth" | "end") => {
    // The window ended between the list and the click: show the field. No error text, the route changed nothing.
    if (isReauthRequired(error)) {
      reauthDone.current = false;
      setAskPassword(true);
      return;
    }
    if (error instanceof ApiClientError) {
      if (stage === "reauth" && error.status === 401) {
        form.setError("password", { type: "server", message: WRONG_PASSWORD_TEXT });
        return;
      }
      if (error.status === 429) {
        setTooMany(true);
        return;
      }
      if (stage === "end" && error.status === 404 && target.kind === "one") {
        setNotice({ title: "Akhiri Sesi", message: ALREADY_ENDED_TEXT });
        onClose();
        return;
      }
      if (stage === "reauth" && handleApiFormError(error, form.setError)) return;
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
    if (!askPassword) return run(null);
    return form.handleSubmit((values) => run(values.password))(event);
  };

  const footerLabel = busy ? "Memproses..." : uncertain ? "Kirim Ulang" : copy.confirm;

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{copy.title}</DialogTitle>
          <DialogDescription>{copy.description}</DialogDescription>
        </DialogHeader>
        <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
          {uncertain && (
            <Alert variant="warning">
              <AlertTitle>Status belum pasti</AlertTitle>
              <AlertDescription>
                Belum diketahui apakah sesi sudah berakhir. Kirim ulang untuk memastikan. Mengirim ulang aman.
              </AlertDescription>
            </Alert>
          )}
          {tooMany && (
            <Alert variant="destructive">
              <AlertDescription>{TOO_MANY_ATTEMPTS_TEXT}</AlertDescription>
            </Alert>
          )}
          {askPassword && !uncertain && (
            <InputForm
              name="password"
              control={form.control}
              label="Kata Sandi"
              type="password"
              autoComplete="current-password"
              required
              error={form.formState.errors.password}
            />
          )}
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
