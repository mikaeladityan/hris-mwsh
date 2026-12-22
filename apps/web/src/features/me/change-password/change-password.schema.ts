import { z } from "zod";
import { RequestMePasswordSchema, toRequestMePassword } from "@hris/shared/me/me.schema";

// The request schema of `@hris/shared` plus the confirm field, which never goes on the wire (FF02).
// `RequestMePasswordSchema` is an unrefined object, so it can be extended before the refine (Zod 4).
export const ChangePasswordFormSchema = RequestMePasswordSchema.extend({
    confirm_password: z.string({ message: "Ulangi kata sandi baru" }).min(1, "Ulangi kata sandi baru"),
}).refine((values) => values.new_password === values.confirm_password, {
    path: ["confirm_password"],
    message: "Kata sandi baru tidak sama",
});
export type ChangePasswordFormValues = z.input<typeof ChangePasswordFormSchema>;

/** Form value → the generated request. The confirm field stays in the form. */
export const toChangePasswordRequest = (values: z.output<typeof ChangePasswordFormSchema>) =>
    toRequestMePassword({ current_password: values.current_password, new_password: values.new_password });
