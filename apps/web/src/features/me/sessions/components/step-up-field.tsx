import type { UseFormReturn } from "react-hook-form";
import type { RequestMeReauthFormValues } from "@hris/shared/me/me.schema";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { InputForm } from "@/components/ui/form/input";
import { TOO_MANY_ATTEMPTS_TEXT } from "../use.step-up";

type Props = {
  form: UseFormReturn<RequestMeReauthFormValues>;
  askPassword: boolean;
  tooMany: boolean;
};

/** The "Kata Sandi" field of a step-up and the 429 alert. The field shows only while `askPassword` is true. */
export function StepUpField({ form, askPassword, tooMany }: Props) {
  return (
    <>
      {tooMany && (
        <Alert variant="destructive">
          <AlertDescription>{TOO_MANY_ATTEMPTS_TEXT}</AlertDescription>
        </Alert>
      )}
      {askPassword && (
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
    </>
  );
}
