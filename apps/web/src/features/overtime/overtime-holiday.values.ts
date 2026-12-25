// The decision form of the holiday work dialog (overtime ui.md → Forms; BR11). `REFUSE` needs a note of 10 to 500 characters.
// `APPROVE` takes an optional note of 1 to 500 characters. The bounds come from `@hris/shared` (FF02). No `z.coerce` (FF04).
import { RequestOvertimeHolidayDecisionSchema } from "@hris/shared/overtime/overtime.schema";
import { z } from "zod";
import type { OvertimeHolidayDecisionDTO } from "@/lib/contract-types";
import type { OvertimeHolidayDecisionCommand } from "./use.overtime";

// The shared schema also holds the key. The form has no key yet (the hook adds it), so a fixed valid one stands in.
const PLACEHOLDER_KEY = "00000000-0000-4000-8000-000000000000";

const FormShape = z.object({ note: z.string() });

export type HolidayDecisionFormValues = z.input<typeof FormShape>;

export const holidayDecisionDefaults = (): HolidayDecisionFormValues => ({ note: "" });

export const holidayDecisionSchema = (decision: OvertimeHolidayDecisionDTO) =>
    FormShape.superRefine((values, ctx) => {
        // The rule of the note (bounds, `REFUSE` needs 10 characters) lives in the shared schema (FF02). The form only turns an
        // empty text into "no note" and stands in for the fields that the form does not hold.
        const text = values.note.trim();
        const shared = RequestOvertimeHolidayDecisionSchema.safeParse({
            decision,
            expected_proposal_revision: 1,
            ...(text === "" ? {} : { note: text }),
            idempotency_key: PLACEHOLDER_KEY,
        });
        if (shared.success) return;
        const issue = shared.error.issues.find((item) => item.path[0] === "note");
        if (issue) ctx.addIssue({ code: "custom", path: ["note"], message: issue.message });
    });

/** The command without its key. `expected_proposal_revision` is the `proposal_revision` that the row showed. */
export function toHolidayDecisionBody(
    decision: OvertimeHolidayDecisionDTO,
    values: HolidayDecisionFormValues,
    expectedProposalRevision: number,
): OvertimeHolidayDecisionCommand {
    const note = values.note.trim();
    return note === ""
        ? { decision, expected_proposal_revision: expectedProposalRevision }
        : { decision, expected_proposal_revision: expectedProposalRevision, note };
}
