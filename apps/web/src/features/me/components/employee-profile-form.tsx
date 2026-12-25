import { useRef } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import type { ResponseMeProfileDTO } from "@/lib/contract-types";
import { errorAtom } from "@/shared/store";
import { USERNAME_HELPER_TEXT } from "@hris/shared/lib/username";
import { employeeProfileSchema, toProfileRequest, type EmployeeProfileValues } from "../employee-profile.schema";
import { useFormMe } from "../use.me";
import { useFormMeUsername } from "../use.me-username";
import { reportFormError } from "./profile-form-error";
import { tooSoonMessage, usernameErrorMessage } from "./username-form";

const valuesOf = ({ account, profile }: ResponseMeProfileDTO): EmployeeProfileValues => ({
  first_name: profile.first_name,
  last_name: profile.last_name ?? "",
  phone: profile.phone ?? "",
  whatsapp: profile.whatsapp ?? "",
  username: account.username ?? "",
});

/**
 * "Profil Saya" of the employee app (schedule BR65, AC164): one form and one button. The API has two requests. The profile goes
 * first, because a username change starts a waiting time (employee BR59) and must not run when the rest fails.
 */
export function EmployeeProfileForm({ me }: { me: ResponseMeProfileDTO }) {
  const { updateProfile } = useFormMe();
  const { setUsername } = useFormMeUsername();
  const setErr = useSetAtom(errorAtom);
  // What the server holds. A part that is saved is not sent again when the other part failed.
  const saved = useRef(valuesOf(me));
  const form = useForm<EmployeeProfileValues>({
    resolver: (values, context, options) => zodResolver(employeeProfileSchema(saved.current.username))(values, context, options),
    defaultValues: saved.current,
  });
  const nextChangeAt = me.account.username_next_change_at;
  const locked = nextChangeAt != null && new Date(nextChangeAt).getTime() > Date.now();
  const busy = updateProfile.isPending || setUsername.isPending;

  const onSubmit = form.handleSubmit(async (values) => {
    const usernameChanged = !locked && values.username !== saved.current.username;
    const body = toProfileRequest(values);
    const profileChanged = JSON.stringify(body) !== JSON.stringify(toProfileRequest(saved.current));
    if (profileChanged || !usernameChanged) {
      try {
        await updateProfile.mutateAsync(body);
        saved.current = { ...values, username: saved.current.username };
      } catch (error) {
        reportFormError(error, form.setError, setErr);
        return;
      }
    }
    if (!usernameChanged) return;
    try {
      await setUsername.mutateAsync({ username: values.username });
      saved.current = values;
    } catch (error) {
      // An answer without a field message shows as a toast of the hook.
      const message = usernameErrorMessage(error);
      if (message) form.setError("username", { type: "server", message });
    }
  });

  return (
    <Form methods={form} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
      <InputForm control={form.control} name="first_name" label="Nama Depan" autoComplete="given-name" required />
      <InputForm control={form.control} name="last_name" label="Nama Belakang" autoComplete="family-name" />
      <InputForm control={form.control} name="phone" label="No. Telepon" type="tel" autoComplete="tel" />
      <InputForm control={form.control} name="whatsapp" label="WhatsApp" type="tel" autoComplete="off" />
      <div className="flex flex-col gap-1.5">
        <InputForm
          control={form.control}
          name="username"
          label="Username"
          maxLength={3}
          autoComplete="off"
          autoCapitalize="none"
          disabled={locked}
          aria-describedby="username-help"
        />
        <p id="username-help" className="text-xs text-muted-foreground">
          {locked && nextChangeAt ? tooSoonMessage(nextChangeAt) : `${USERNAME_HELPER_TEXT} Dipakai untuk masuk.`}
        </p>
      </div>
      <Button type="submit" disabled={busy} className="mt-1 h-12 w-full text-base">
        {busy ? "Menyimpan..." : "Simpan"}
      </Button>
    </Form>
  );
}
