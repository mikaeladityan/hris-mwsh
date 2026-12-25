import { RequestQuietHoursVersionBaseSchema } from "@hris/shared/settings/quiet-hours.schema";
import type { z } from "zod";

// The page form is the shared form schema without `idempotency_key`: the command hook adds the key (FS10).
// Zod 4 forbids `.omit()` on a refined schema, so it starts from the base and repeats the one cross-field rule.
export const QuietHoursFormSchema = RequestQuietHoursVersionBaseSchema.omit({ idempotency_key: true }).superRefine((form, ctx) => {
    if (form.start === form.end) {
        ctx.addIssue({ code: "custom", path: ["end"], message: "Jam selesai harus berbeda dari jam mulai" });
    }
});

export type QuietHoursFormInput = z.input<typeof QuietHoursFormSchema>;
