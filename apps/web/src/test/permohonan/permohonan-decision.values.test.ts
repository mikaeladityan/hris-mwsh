// The command of a decision (permohonan ui.md → Decision, AC2, AC3): an optional note of 1 to 500 characters, and the step
// that the approver saw. The idempotency key is not here: the outcome layer adds it (FS10, FS12).
import { describe, expect, it } from "vitest";
import { toDecisionCommand } from "@/features/permohonan/permohonan-decision.values";

describe("toDecisionCommand", () => {
    it("sends the decision and the step the approver saw, with no note key for an empty note", () => {
        expect(toDecisionCommand("APPROVE", 2, "")).toEqual({ ok: true, command: { decision: "APPROVE", step_order: 2 } });
        expect(toDecisionCommand("REJECT", 1, "   ")).toEqual({ ok: true, command: { decision: "REJECT", step_order: 1 } });
    });

    it("sends a trimmed note", () => {
        expect(toDecisionCommand("REJECT", 1, "  Tanggal bentrok  ")).toEqual({
            ok: true,
            command: { decision: "REJECT", step_order: 1, note: "Tanggal bentrok" },
        });
    });

    it("refuses a note above 500 characters with the Indonesian message", () => {
        expect(toDecisionCommand("APPROVE", 1, "x".repeat(501))).toEqual({ ok: false, message: "Catatan maksimal 500 karakter" });
    });
});
