// Form schemas of the two decision dialogs. Both notes are optional text in the form: an empty note is
// left out of the wire body (D9). The shared request schemas stay the source of the limits.
import { z } from "zod";
import { RequestSettingsChangeApproveSchema, RequestSettingsChangeRejectSchema } from "@hris/shared/settings/change.schema";
import type { RequestSettingsChangeApproveDTO, RequestSettingsChangeRejectDTO } from "@/lib/contract-types";

const noteMax = 500;

const OptionalNoteSchema = z.string({ message: "Catatan harus berupa teks" }).trim().max(noteMax, `Catatan maksimal ${noteMax} karakter`);

export const ApproveFormSchema = RequestSettingsChangeApproveSchema.omit({ idempotency_key: true }).extend({ note: OptionalNoteSchema });
export type ApproveFormValues = z.input<typeof ApproveFormSchema>;

export const RejectFormSchema = RequestSettingsChangeRejectSchema.omit({ idempotency_key: true }).extend({ note: OptionalNoteSchema });
export type RejectFormValues = z.input<typeof RejectFormSchema>;

type WithoutKey<T> = Omit<T, "idempotency_key">;

export function toApproveBody(values: ApproveFormValues): WithoutKey<RequestSettingsChangeApproveDTO> {
    const note = values.note.trim();
    return note ? { password: values.password, note } : { password: values.password };
}

export function toRejectBody(values: RejectFormValues): WithoutKey<RequestSettingsChangeRejectDTO> {
    const note = values.note.trim();
    return note ? { note } : {};
}
