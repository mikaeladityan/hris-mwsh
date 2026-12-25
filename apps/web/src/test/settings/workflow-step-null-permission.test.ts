import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/workflow/workflow.functions", () => ({
    workflowListFn: vi.fn(),
    workflowDetailFn: vi.fn(),
    workflowVersionListFn: vi.fn(),
    workflowVersionDetailFn: vi.fn(),
    workflowVersionCreateFn: vi.fn(),
}));

import * as wfFns from "@/features/settings/workflow/workflow.functions";
import * as workflowService from "@/features/settings/workflow/workflow.service";
import type { ResponseSettingsWorkflowVersionDetailDTO } from "@/lib/contract-types";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.resetAllMocks());

const VERSION_ID = "11111111-1111-4111-8111-111111111111";

// StepEditorNullApproverPermission (T10, N5): a step of kind ATASAN has a null approver_permission.
describe("workflow step with a null approver_permission", () => {
    it("versionDetail returns a null approver_permission as null and keeps the permission of the other step", async () => {
        const wire: Pick<ResponseSettingsWorkflowVersionDetailDTO, "steps"> = {
            steps: [
                { order: 1, approver_permission: null, approver_kind: "ATASAN", condition: null, time_limit_hours: 72, escalation_permission: "company:access:all" },
                { order: 2, approver_permission: "permohonan:hr-step:approve", approver_kind: "PERMISSION", condition: null, time_limit_hours: 24, escalation_permission: "company:access:all" },
            ],
        };
        vi.mocked(wfFns.workflowVersionDetailFn).mockResolvedValueOnce(ok(wire));

        const detail = await workflowService.versionDetail("permohonan.time_off", VERSION_ID);

        expect(detail.steps.map((step) => step.approver_permission)).toEqual([null, "permohonan:hr-step:approve"]);
    });
});
