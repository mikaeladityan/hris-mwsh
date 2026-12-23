import { useRef, useState } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { RequestMeReauthSchema, toRequestMeReauth, type RequestMeReauthFormValues } from "@hris/shared/me/me.schema";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { isReauthRequired } from "./sessions.reauth";
import { needsStepUp } from "./sessions.format";
import { useFormMeReauth } from "./use.sessions";

export const WRONG_PASSWORD_TEXT = "Kata sandi salah.";
export const TOO_MANY_ATTEMPTS_TEXT = "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.";

/** Which call failed: the password entry (`reauth`) or the action behind it (`action`). */
export type StepUpStage = "reauth" | "action";

/**
 * The step-up (recent authentication) of a dangerous action (SP-BR9, SP-BR13): the password field, the entry call
 * `POST /me/reauth`, and the answers of the API. Shared by the dialogs "Akhiri Sesi" and "Mulai act-as".
 * `stepUpValidUntil`: the end of the window when the caller knows it (the device list). `undefined` means unknown: the field
 * stays hidden until the API answers 403 `REAUTH_REQUIRED`, which the API gives with no side effect.
 */
export function useStepUp(stepUpValidUntil: string | null | undefined) {
  const reauth = useFormMeReauth();
  const [askPassword, setAskPassword] = useState(() => stepUpValidUntil !== undefined && needsStepUp(stepUpValidUntil, new Date()));
  const [tooMany, setTooMany] = useState(false);
  // A resend skips the password entry that the API accepted already.
  const reauthDone = useRef(false);
  const form = useForm<RequestMeReauthFormValues>({
    resolver: zodResolver(RequestMeReauthSchema),
    defaultValues: { password: "" },
  });

  /** Runs the password entry when `password` is not null and it was not accepted yet. Throws the API error. */
  const enter = async (password: string | null): Promise<void> => {
    setTooMany(false);
    if (password === null || reauthDone.current) return;
    await reauth.mutateAsync(toRequestMeReauth({ password }));
    reauthDone.current = true;
  };

  /**
   * Shows what the step-up answers mean. Returns true when it handled the error (the caller adds no toast).
   * 403 `REAUTH_REQUIRED` opens the field with no error text. A wrong password (401 of the entry) is a field error.
   * 429 is an alert. A 422 of the entry goes to the field.
   */
  const handle = (error: unknown, stage: StepUpStage): boolean => {
    if (isReauthRequired(error)) {
      reauthDone.current = false;
      setAskPassword(true);
      return true;
    }
    if (!(error instanceof ApiClientError)) return false;
    if (error.status === 429) {
      setTooMany(true);
      return true;
    }
    if (stage !== "reauth") return false;
    if (error.status === 401) {
      form.setError("password", { type: "server", message: WRONG_PASSWORD_TEXT });
      return true;
    }
    return handleApiFormError(error, form.setError);
  };

  return { askPassword, tooMany, form, enter, handle };
}
