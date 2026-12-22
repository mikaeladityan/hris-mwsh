import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/lookup/lookup.functions", () => ({
    lookupCompanyListFn: vi.fn(),
    lookupLocationListFn: vi.fn(),
    lookupReferenceItemListFn: vi.fn(),
}));
vi.mock("@/features/settings/scope-target/scope-target.functions", () => ({
    scopeTargetListFn: vi.fn(),
}));

import * as lookupFns from "@/features/settings/lookup/lookup.functions";
import * as lookupService from "@/features/settings/lookup/lookup.service";
import * as targetFns from "@/features/settings/scope-target/scope-target.functions";
import * as scopeTargetService from "@/features/settings/scope-target/scope-target.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
afterEach(() => vi.resetAllMocks());

const COMPANY_ID = "33333333-3333-4333-8333-333333333333";

describe("lookupService", () => {
    it("companies sends search, page and take", async () => {
        vi.mocked(lookupFns.lookupCompanyListFn).mockResolvedValueOnce(ok({ items: [] }));
        await lookupService.companies({ search: "a", page: 1, take: 20 });
        expect(vi.mocked(lookupFns.lookupCompanyListFn).mock.calls).toEqual([[{ data: { query: { search: "a", page: 1, take: 20 } } }]]);
    });

    it("locations sends company_id, search, page and take", async () => {
        vi.mocked(lookupFns.lookupLocationListFn).mockResolvedValueOnce(ok({ items: [] }));
        await lookupService.locations({ company_id: COMPANY_ID, search: "a", page: 1, take: 20 });
        expect(vi.mocked(lookupFns.lookupLocationListFn).mock.calls).toEqual([
            [{ data: { query: { company_id: COMPANY_ID, search: "a", page: 1, take: 20 } } }],
        ]);
    });

    it("referenceItems sends the kind as a path param", async () => {
        vi.mocked(lookupFns.lookupReferenceItemListFn).mockResolvedValueOnce(ok({ items: [] }));
        await lookupService.referenceItems("employee_type", { page: 1, take: 20 });
        expect(vi.mocked(lookupFns.lookupReferenceItemListFn).mock.calls).toEqual([
            [{ data: { params: { kind: "employee_type" }, query: { page: 1, take: 20 } } }],
        ]);
    });
});

describe("scopeTargetService", () => {
    it("list sends level, search, page and take", async () => {
        vi.mocked(targetFns.scopeTargetListFn).mockResolvedValueOnce(ok({ items: [] }));
        await scopeTargetService.list({ level: "division", search: "p", page: 1, take: 20 });
        expect(vi.mocked(targetFns.scopeTargetListFn).mock.calls).toEqual([
            [{ data: { query: { level: "division", search: "p", page: 1, take: 20 } } }],
        ]);
    });

    it("list throws ApiClientError 404 for a target outside the scope", async () => {
        vi.mocked(targetFns.scopeTargetListFn).mockResolvedValueOnce({ ok: false, status: 404, message: "x" } as never);
        await expect(scopeTargetService.list({ level: "company", page: 1, take: 20 })).rejects.toMatchObject({ status: 404 });
    });
});
