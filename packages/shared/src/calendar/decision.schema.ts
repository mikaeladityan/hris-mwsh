import { z } from "zod";
import type { ContractSchema } from "../lib/contract.js";

// Form of the reject dialog (docs/modules/calendar/api.md endpoint 12). The reason may be empty, at most 500 characters.
// Approve and cancel send no body, so they have no schema.
export const RequestCalendarChangeRejectSchema = z
  .object({
    reason: z.string({ message: "Alasan harus berupa teks" }).max(500, "Alasan maksimal 500 karakter"),
  })
  .strict();
export type RequestCalendarChangeRejectFormValues = z.input<typeof RequestCalendarChangeRejectSchema>;

export const toRequestCalendarChangeReject = (values: z.output<typeof RequestCalendarChangeRejectSchema>) =>
  ({ reason: values.reason }) satisfies ContractSchema<"RequestCalendarChangeReject">;
