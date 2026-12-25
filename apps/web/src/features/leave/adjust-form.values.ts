// The form of the adjust side panel (leave ui.md → Forms, BR15). `days` is text in the form (a decimal comma is allowed) and
// a number on the wire (AC18: the form never sends `units`). The bounds come from `@hris/shared`; no `z.coerce` (FF04).
import { LeaveAdjustmentDaysSchema, LeaveAdjustmentReasonSchema, LeaveBucketSchema } from "@hris/shared/leave/common.schema";
import { z } from "zod";
import type { LeaveAdjustmentCommand } from "./use.leave";

const NUMBER_TEXT = /^[+-]?\d+(\.\d+)?$/;
/** The text after the decimal separator: nothing, zeros, or a five with zeros after it. */
const HALF_DAY_FRACTION = /^(0*|50*)$/;

/** "1,5" and "1.5" read the same. Returns NaN for text that is not a number. */
const readDays = (text: string): number => (NUMBER_TEXT.test(text.replace(",", ".")) ? Number(text.replace(",", ".")) : Number.NaN);

const DaysTextSchema = z
    .string({ message: "Hari harus berupa angka" })
    .trim()
    .superRefine((text, ctx) => {
        if (text === "") return ctx.addIssue({ code: "custom", message: "Hari wajib diisi" });
        const days = readDays(text);
        if (Number.isNaN(days)) return ctx.addIssue({ code: "custom", message: "Hari harus berupa angka" });
        // `Number` rounds a long fraction to a half day, so the text is checked before the number (BR15).
        if (!HALF_DAY_FRACTION.test(text.replace(",", ".").split(".")[1] ?? "")) {
            return ctx.addIssue({ code: "custom", message: "Hari harus kelipatan 0,5" });
        }
        const checked = LeaveAdjustmentDaysSchema.safeParse(days);
        if (!checked.success) for (const issue of checked.error.issues) ctx.addIssue({ code: "custom", message: issue.message });
    });

export const AdjustFormSchema = z.object({
    bucket: LeaveBucketSchema,
    days: DaysTextSchema,
    reason: z.string({ message: "Alasan harus berupa teks" }).trim().pipe(LeaveAdjustmentReasonSchema),
});
export type AdjustFormValues = z.input<typeof AdjustFormSchema>;

/** Step 1 of the upload wizard: the one reason for every row (BR16). The file is held apart by the wizard. */
export const ImportReasonFormSchema = z.object({ reason: z.string({ message: "Alasan harus berupa teks" }).trim().pipe(LeaveAdjustmentReasonSchema) });
export type ImportReasonFormValues = z.input<typeof ImportReasonFormSchema>;
export const importReasonDefaults = (): ImportReasonFormValues => ({ reason: "" });

export const adjustFormDefaults =(): AdjustFormValues => ({ bucket: "ANNUAL", days: "", reason: "" });

/** The wire command without the key the form never owns (the session command adds one per attempt, FS10, FS12). */
export function toAdjustCommand(values: AdjustFormValues): LeaveAdjustmentCommand {
    const parsed = AdjustFormSchema.parse(values);
    return { bucket: parsed.bucket, days: readDays(parsed.days), reason: parsed.reason };
}
