import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/workflow/workflow.functions", () => ({
    workflowListFn: vi.fn(),
    workflowDetailFn: vi.fn(),
    workflowVersionListFn: vi.fn(),
    workflowVersionDetailFn: vi.fn(),
    workflowVersionCreateFn: vi.fn(),
}));
vi.mock("@/features/settings/template/template.functions", () => ({
    templateListFn: vi.fn(),
    templateDetailFn: vi.fn(),
    templateVersionListFn: vi.fn(),
    templateVersionCreateFn: vi.fn(),
}));

import * as wfFns from "@/features/settings/workflow/workflow.functions";
import * as workflowService from "@/features/settings/workflow/workflow.service";
import * as tplFns from "@/features/settings/template/template.functions";
import * as templateService from "@/features/settings/template/template.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.resetAllMocks());

const VERSION_ID = "11111111-1111-4111-8111-111111111111";
const COMPANY_ID = "33333333-3333-4333-8333-333333333333";
const REQUEST_KEY = "22222222-2222-4222-8222-222222222222";

describe("workflowService", () => {
    it("list sends search, page and take", async () => {
        vi.mocked(wfFns.workflowListFn).mockResolvedValueOnce(ok({ items: [] }));
        await workflowService.list({ search: "approval", page: 1, take: 50 });
        expect(vi.mocked(wfFns.workflowListFn).mock.calls).toEqual([[{ data: { query: { search: "approval", page: 1, take: 50 } } }]]);
    });

    it("detail sends the key", async () => {
        vi.mocked(wfFns.workflowDetailFn).mockResolvedValueOnce(ok({ key: "test.flow" }));
        await workflowService.detail("test.flow");
        expect(vi.mocked(wfFns.workflowDetailFn).mock.calls).toEqual([[{ data: { params: { key: "test.flow" } } }]]);
    });

    it("listVersions sends the key and company_id", async () => {
        vi.mocked(wfFns.workflowVersionListFn).mockResolvedValueOnce(ok({ items: [] }));
        await workflowService.listVersions("test.flow", { company_id: COMPANY_ID, page: 1, take: 50 });
        expect(vi.mocked(wfFns.workflowVersionListFn).mock.calls).toEqual([
            [{ data: { params: { key: "test.flow" }, query: { company_id: COMPANY_ID, page: 1, take: 50 } } }],
        ]);
    });

    it("versionDetail sends the key and the version id", async () => {
        vi.mocked(wfFns.workflowVersionDetailFn).mockResolvedValueOnce(ok({ id: VERSION_ID }));
        await workflowService.versionDetail("test.flow", VERSION_ID);
        expect(vi.mocked(wfFns.workflowVersionDetailFn).mock.calls).toEqual([
            [{ data: { params: { key: "test.flow", versionId: VERSION_ID } } }],
        ]);
    });

    it("createVersion sends the body with its idempotency_key", async () => {
        vi.mocked(wfFns.workflowVersionCreateFn).mockResolvedValueOnce(ok({ id: VERSION_ID }));
        const body = {
            company_id: null,
            effective_from: "2027-01-01",
            reason: "New steps",
            steps: [{ approver_permission: "settings:approve", condition: null, time_limit_hours: 72, escalation_permission: null }],
            idempotency_key: REQUEST_KEY,
        };
        await workflowService.createVersion("test.flow", body as never);
        expect(vi.mocked(wfFns.workflowVersionCreateFn).mock.calls).toEqual([
            [{ data: { params: { key: "test.flow" }, body } }],
        ]);
    });
});

describe("templateService", () => {
    it("list sends search and kind", async () => {
        vi.mocked(tplFns.templateListFn).mockResolvedValueOnce(ok({ items: [] }));
        await templateService.list({ search: "reset", kind: "notification", page: 1, take: 50 });
        expect(vi.mocked(tplFns.templateListFn).mock.calls).toEqual([
            [{ data: { query: { search: "reset", kind: "notification", page: 1, take: 50 } } }],
        ]);
    });

    it("detail sends the key", async () => {
        vi.mocked(tplFns.templateDetailFn).mockResolvedValueOnce(ok({ key: "test.tpl" }));
        await templateService.detail("test.tpl");
        expect(vi.mocked(tplFns.templateDetailFn).mock.calls).toEqual([[{ data: { params: { key: "test.tpl" } } }]]);
    });

    it("listVersions sends the key, page and take", async () => {
        vi.mocked(tplFns.templateVersionListFn).mockResolvedValueOnce(ok({ items: [] }));
        await templateService.listVersions("test.tpl", { page: 2, take: 50 });
        expect(vi.mocked(tplFns.templateVersionListFn).mock.calls).toEqual([
            [{ data: { params: { key: "test.tpl" }, query: { page: 2, take: 50 } } }],
        ]);
    });

    it("createVersion sends the body with its idempotency_key", async () => {
        vi.mocked(tplFns.templateVersionCreateFn).mockResolvedValueOnce(ok({ id: VERSION_ID }));
        const body = { title: "Halo", body: "Isi {{name}}", effective_from: "2027-01-01", reason: "Wording", idempotency_key: REQUEST_KEY };
        await templateService.createVersion("test.tpl", body);
        expect(vi.mocked(tplFns.templateVersionCreateFn).mock.calls).toEqual([
            [{ data: { params: { key: "test.tpl" }, body } }],
        ]);
    });
});
