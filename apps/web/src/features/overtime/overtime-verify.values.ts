// The verification form of `/lembur/verifikasi/$id` (overtime ui.md → Forms; BR8, AC26). HR may only lower the value. The
// reason is required when the value differs from the proposal and for every correction of an earlier verification, also
// when the value goes back up to the proposal. The bounds come from `@hris/shared` (FF02). No `z.coerce` (FF04).
import { OvertimeReasonSchema } from "@hris/shared/overtime/common.schema";
import { z } from "zod";
import type { OvertimeVerificationCommand } from "./use.overtime";

const WHOLE_NUMBER = /^\d+$/;

const FormShape = z.object({ verified_minutes: z.string(), reason: z.string() });

export type VerifyFormValues = z.input<typeof FormShape>;

/** The first verification starts at the proposal; a correction starts at the current value. */
export const verifyFormDefaults = (realization: { proposed_minutes: number; verified_minutes: number | null }): VerifyFormValues => ({
    verified_minutes: String(realization.verified_minutes ?? realization.proposed_minutes),
    reason: "",
});

/** `revisionNo` is the `revision_no` that the page loaded: above 0 means a correction. */
export const verifyFormSchema = (proposedMinutes: number, revisionNo: number) =>
    FormShape.superRefine((values, ctx) => {
        const text = values.verified_minutes.trim();
        const minutes = WHOLE_NUMBER.test(text) ? Number(text) : null;
        if (text === "") ctx.addIssue({ code: "custom", path: ["verified_minutes"], message: "Menit terverifikasi wajib diisi" });
        else if (minutes === null) ctx.addIssue({ code: "custom", path: ["verified_minutes"], message: "Menit harus bilangan bulat, 0 atau lebih" });
        else if (minutes > proposedMinutes) {
            ctx.addIssue({ code: "custom", path: ["verified_minutes"], message: `Menit tidak boleh melebihi usulan (${proposedMinutes} menit)` });
        }
        const reason = values.reason.trim();
        const needsReason = revisionNo > 0 || (minutes !== null && minutes !== proposedMinutes);
        if (!needsReason && reason === "") return;
        if (reason === "") ctx.addIssue({ code: "custom", path: ["reason"], message: "Alasan wajib diisi" });
        else {
            const parsed = OvertimeReasonSchema.safeParse(reason);
            if (!parsed.success) for (const issue of parsed.error.issues) ctx.addIssue({ code: "custom", path: ["reason"], message: issue.message });
        }
    });

/** The command without its key. `expected_revision` is the `revision_no` that the page loaded (0 for the first one). */
export function toVerifyBody(values: VerifyFormValues, expectedRevision: number): OvertimeVerificationCommand {
    const reason = values.reason.trim();
    const verified_minutes = Number(values.verified_minutes.trim());
    return reason === "" ? { verified_minutes, expected_revision: expectedRevision } : { verified_minutes, reason, expected_revision: expectedRevision };
}
