// The step form of the workflow version page (settings delta-time-off §1, amendment A3). The kind rule comes from the shared
// request schema (one source, FF02): a PERMISSION step needs a key of 1 to 100 characters, an ATASAN step has none.
import { describe, expect, it } from "vitest";
import {
    ALWAYS,
    emptyStep,
    fromWorkflowVersionRequest,
    toWorkflowVersionRequest,
    WorkflowVersionFormSchema,
    type WorkflowStepFormValues,
    type WorkflowVersionFormValues,
} from "@/features/settings/workflow/workflow-form.schema";

const COMPANY_ID = "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f";

const step = (over: Partial<WorkflowStepFormValues> = {}): WorkflowStepFormValues => ({
    ...emptyStep(),
    approver_permission: "settings:approve",
    escalation_permission: "company:access:all",
    ...over,
});
const form = (steps: WorkflowStepFormValues[]): WorkflowVersionFormValues => ({ company: COMPANY_ID, effective_from: "2027-01-01", reason: "Ganti penyetuju", steps });
const messagesOf = (result: { success: boolean; error?: { issues: Array<{ path: PropertyKey[]; message: string }> } }, field: string) =>
    (result.error?.issues ?? []).filter((issue) => issue.path.includes(field)).map((issue) => issue.message);

describe("WorkflowVersionFormSchema step kind", () => {
    it("starts a new step as a PERMISSION step without a key", () => {
        expect(emptyStep()).toMatchObject({ approver_kind: "PERMISSION", approver_permission: "", condition: ALWAYS });
    });

    it("accepts an ATASAN step without a key", () => {
        expect(WorkflowVersionFormSchema.safeParse(form([step({ approver_kind: "ATASAN", approver_permission: "" })])).success).toBe(true);
    });

    it("requires a key for a PERMISSION step", () => {
        const result = WorkflowVersionFormSchema.safeParse(form([step({ approver_permission: "" })]));
        expect(result.success).toBe(false);
        expect(messagesOf(result, "approver_permission")).toEqual(["Penyetuju wajib dipilih"]);
    });

    it("keeps the 100 character limit of a PERMISSION key (review toa3-r1-s0-F1)", () => {
        const long = WorkflowVersionFormSchema.safeParse(form([step({ approver_permission: "k".repeat(101) })]));
        expect(messagesOf(long, "approver_permission")).toEqual(["Penyetuju maksimal 100 karakter"]);
        expect(WorkflowVersionFormSchema.safeParse(form([step({ approver_permission: "k".repeat(100) })])).success).toBe(true);
    });

    it("refuses an unknown kind", () => {
        const result = WorkflowVersionFormSchema.safeParse(form([step({ approver_kind: "BOSS" as never })]));
        expect(result.success).toBe(false);
    });
});

describe("toWorkflowVersionRequest and fromWorkflowVersionRequest (A3)", () => {
    it("sends the kind, and a null key for an ATASAN step", () => {
        const parsed = WorkflowVersionFormSchema.parse(
            form([step({ approver_kind: "ATASAN", approver_permission: "" }), step({ condition: "amount_over_limit", time_limit_hours: 48 })]),
        );
        expect(toWorkflowVersionRequest(parsed).steps).toEqual([
            { approver_kind: "ATASAN", approver_permission: null, condition: null, time_limit_hours: 24, escalation_permission: "company:access:all" },
            { approver_kind: "PERMISSION", approver_permission: "settings:approve", condition: "amount_over_limit", time_limit_hours: 48, escalation_permission: "company:access:all" },
        ]);
    });

    it("drops a key that stays in an ATASAN row after the user switched the kind", () => {
        const parsed = WorkflowVersionFormSchema.parse(form([step({ approver_kind: "ATASAN", approver_permission: "settings:approve" })]));
        expect(toWorkflowVersionRequest(parsed).steps[0]).toMatchObject({ approver_kind: "ATASAN", approver_permission: null });
    });

    it("restores the rows of a stored body: a null key shows as an empty key, an absent kind as PERMISSION", () => {
        const body = toWorkflowVersionRequest(WorkflowVersionFormSchema.parse(form([step({ approver_kind: "ATASAN", approver_permission: "" }), step()])));
        const restored = fromWorkflowVersionRequest(body);
        expect(restored.steps[0]).toMatchObject({ approver_kind: "ATASAN", approver_permission: "" });
        expect(restored.steps[1]).toMatchObject({ approver_kind: "PERMISSION", approver_permission: "settings:approve" });
        const old = fromWorkflowVersionRequest({ ...body, steps: [{ approver_permission: "settings:approve", condition: null, time_limit_hours: 24, escalation_permission: "company:access:all" }] });
        expect(old.steps[0]).toMatchObject({ approver_kind: "PERMISSION" });
    });
});
