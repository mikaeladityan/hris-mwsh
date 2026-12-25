// The verification form of `/lembur/verifikasi/$id` (overtime ui.md → Forms; BR8, AC26). HR may only lower the value. The
// reason is required when the value differs from the proposal and for every correction of an earlier verification, also
// when the value goes back up to the proposal. The bounds come from `@hris/shared` (FF02). No `z.coerce` (FF04).
import { OvertimeReasonSchema } from "@hris/shared/overtime/common.schema";
import { RequestOvertimeVerificationSchema } from "@hris/shared/overtime/overtime.schema";
import { z } from "zod";
import type { ResponseOvertimeRealizationDTO } from "@/lib/contract-types";
import type { OvertimeVerificationCommand } from "./use.overtime";

const WHOLE_NUMBER = /^\d+$/;
// The shared schema also holds the key. The form has no key yet (the hook adds it), so a fixed valid one stands in.
const PLACEHOLDER_KEY = "00000000-0000-4000-8000-000000000000";

const FormShape = z.object({ verified_minutes: z.string(), reason: z.string() });

export type VerifyFormValues = z.input<typeof FormShape>;

/** The first verification starts at the proposal; a correction starts at the current value. */
export const verifyFormDefaults = (realization: Pick<ResponseOvertimeRealizationDTO, "proposed_minutes" | "verified_minutes">): VerifyFormValues => ({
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
        // The bounds of the minutes and the reason, and the correction rule, come from the shared schema (FF02).
        // An issue on a field that the form already reported stays out, so a field shows one message.
        if (minutes === null || text === "") {
            // A bad minutes value does not hide a bad reason: the filled reason gets the shared check on its own (tofe-r2-r2-s5-F1).
            const own = reason === "" ? null : OvertimeReasonSchema.safeParse(reason);
            if (own && !own.success) ctx.addIssue({ code: "custom", path: ["reason"], message: own.error.issues[0]?.message ?? "Alasan tidak valid" });
            return;
        }
        const shared = RequestOvertimeVerificationSchema.safeParse({
            verified_minutes: minutes,
            ...(reason === "" ? {} : { reason }),
            expected_revision: revisionNo,
            idempotency_key: PLACEHOLDER_KEY,
        });
        if (shared.success) return;
        const seen = new Set<string>([...(ctx.issues ?? [])].map((issue) => String(issue.path?.[0])));
        for (const issue of shared.error.issues) {
            const field = issue.path[0];
            if ((field !== "verified_minutes" && field !== "reason") || seen.has(field)) continue;
            seen.add(field);
            ctx.addIssue({ code: "custom", path: [field], message: issue.message });
        }
    });

/** The command without its key. `expected_revision` is the `revision_no` that the page loaded (0 for the first one). */
export function toVerifyBody(values: VerifyFormValues, expectedRevision: number): OvertimeVerificationCommand {
    const reason = values.reason.trim();
    const verified_minutes = Number(values.verified_minutes.trim());
    return reason === "" ? { verified_minutes, expected_revision: expectedRevision } : { verified_minutes, reason, expected_revision: expectedRevision };
}
