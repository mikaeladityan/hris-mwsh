// The command of a decision. The note is optional text of 1 to 500 characters (one source: `@hris/shared`, FF02). The key is
// not part of it: the outcome layer adds one `idempotency_key` per attempt (FS10, FS12).
import { PermohonanNoteSchema } from "@hris/shared/permohonan/common.schema";
import type { PermohonanDecisionCommand } from "./use.permohonan";

export type DecisionCommandResult = { ok: true; command: PermohonanDecisionCommand } | { ok: false; message: string };

/** `stepOrder` is the step that the approver saw (`current_step_order`). A difference answers 409 `STALE_STEP`. */
export function toDecisionCommand(decision: "APPROVE" | "REJECT", stepOrder: number, noteText: string): DecisionCommandResult {
    const trimmed = noteText.trim();
    if (trimmed === "") return { ok: true, command: { decision, step_order: stepOrder } };
    const note = PermohonanNoteSchema.safeParse(trimmed);
    if (!note.success) return { ok: false, message: note.error.issues[0]?.message ?? "Catatan tidak valid" };
    return { ok: true, command: { decision, step_order: stepOrder, note: note.data } };
}
