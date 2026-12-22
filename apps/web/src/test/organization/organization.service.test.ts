import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/organization/organization.functions", () => ({
    organizationListAssignmentsFn: vi.fn(),
    organizationCreateAssignmentFn: vi.fn(),
    organizationCancelAssignmentFn: vi.fn(),
    organizationListContractsFn: vi.fn(),
    organizationCreateContractFn: vi.fn(),
    organizationCancelContractFn: vi.fn(),
    organizationListExpiringContractsFn: vi.fn(),
    organizationLookupContractTypesFn: vi.fn(),
    organizationCreateContractTypeFn: vi.fn(),
    organizationUpdateContractTypeFn: vi.fn(),
    organizationDeleteContractTypeFn: vi.fn(),
    organizationLookupDivisionsFn: vi.fn(),
    organizationLookupPositionsFn: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import * as fns from "@/features/organization/organization.functions";
import * as organizationService from "@/features/organization/organization.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, body?: unknown) => ({ ok: false, status, message, body }) as never;

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const COMPANY = "22222222-2222-4222-8222-222222222222";
const KEY = "33333333-3333-4333-8333-333333333333";

describe("organizationService reads (O-AC1, O-AC4, O-AC14, O-AC44, O-AC24, O-AC25)", () => {
    it("assignments sends no as_of for the full history (O-AC44)", async () => {
        vi.mocked(fns.organizationListAssignmentsFn).mockResolvedValueOnce(ok({ items: [] }));
        await organizationService.assignments(ID);
        expect(vi.mocked(fns.organizationListAssignmentsFn).mock.calls).toEqual([[{ data: { params: { id: ID }, query: { as_of: undefined } } }]]);
    });

    it("assignments sends as_of when HR picks a date (O-AC14)", async () => {
        vi.mocked(fns.organizationListAssignmentsFn).mockResolvedValueOnce(ok({ items: [] }));
        await organizationService.assignments(ID, "2026-12-01");
        expect(vi.mocked(fns.organizationListAssignmentsFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, query: { as_of: "2026-12-01" } } }],
        ]);
    });

    it("assignments throws 404 for an employee outside the company scope", async () => {
        vi.mocked(fns.organizationListAssignmentsFn).mockResolvedValueOnce(fail(404, "Not found"));
        const error = await organizationService.assignments(ID).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(404);
    });

    it("contracts passes the id as a path param (O-AC24)", async () => {
        vi.mocked(fns.organizationListContractsFn).mockResolvedValueOnce(ok({ items: [] }));
        await organizationService.contracts(ID);
        expect(vi.mocked(fns.organizationListContractsFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });
});

describe("organizationService worklist (O-AC30, O-AC31, O-AC32)", () => {
    it("expiring sends the URL filters with the fixed page size 25", async () => {
        const page = { items: [], total: 0, page: 2, take: 25, query: {} };
        vi.mocked(fns.organizationListExpiringContractsFn).mockResolvedValueOnce(ok(page));
        const result = await organizationService.expiring({ within_days: 45, company_id: COMPANY, page: 2 });
        expect(vi.mocked(fns.organizationListExpiringContractsFn).mock.calls).toEqual([
            [{ data: { query: { within_days: 45, company_id: COMPANY, page: 2, page_size: 25 } } }],
        ]);
        expect(result).toBe(page);
    });

    it("expiring throws ApiClientError 403 without employee:read", async () => {
        vi.mocked(fns.organizationListExpiringContractsFn).mockResolvedValueOnce(fail(403, "Forbidden"));
        const error = await organizationService.expiring({}).catch((e: unknown) => e);
        expect((error as ApiClientError).status).toBe(403);
    });
});

describe("organizationService lookups (O-AC35, O-AC43; no key)", () => {
    it.each([
        ["divisions", organizationService.divisions, "organizationLookupDivisionsFn"],
        ["positions", organizationService.positions, "organizationLookupPositionsFn"],
        ["contractTypes", organizationService.contractTypes, "organizationLookupContractTypesFn"],
    ] as const)("%s sends search, page, and take as the query", async (_name, call, fnName) => {
        vi.mocked(fns[fnName]).mockResolvedValueOnce(ok({ items: [] }));
        await call({ search: "ab", page: 1, take: 50 });
        expect(vi.mocked(fns[fnName]).mock.calls).toEqual([[{ data: { query: { search: "ab", page: 1, take: 50 } } }]]);
    });
});

describe("organizationService writes (O-AC1, O-AC13, O-AC24, O-AC22, O-AC23)", () => {
    it("createAssignment sends the id and the body with its idempotency_key", async () => {
        const body = {
            assignment_type_id: ID,
            division_id: ID,
            position_id: ID,
            location_id: ID,
            employee_type_id: ID,
            work_arrangement_id: ID,
            start_date: "2026-12-22",
            idempotency_key: KEY,
        };
        vi.mocked(fns.organizationCreateAssignmentFn).mockResolvedValueOnce(ok({ id: ID }));
        await organizationService.createAssignment(ID, body as never);
        expect(vi.mocked(fns.organizationCreateAssignmentFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
    });

    it("createAssignment throws 409 for an overlap (O-AC2)", async () => {
        vi.mocked(fns.organizationCreateAssignmentFn).mockResolvedValueOnce(fail(409, "Tumpang tindih", { code: "CONFLICT" }));
        const error = await organizationService.createAssignment(ID, { idempotency_key: KEY } as never).catch((e: unknown) => e);
        expect((error as ApiClientError).status).toBe(409);
    });

    it("cancelAssignment and cancelContract send the id and the reason (O-AC13)", async () => {
        vi.mocked(fns.organizationCancelAssignmentFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.organizationCancelContractFn).mockResolvedValueOnce(ok({ id: ID }));
        await organizationService.cancelAssignment(ID, { reason: "Salah input" });
        await organizationService.cancelContract(ID, { reason: "Salah input" });
        expect(vi.mocked(fns.organizationCancelAssignmentFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { reason: "Salah input" } } }]]);
        expect(vi.mocked(fns.organizationCancelContractFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { reason: "Salah input" } } }]]);
    });

    it("createContract sends the id and the body with its idempotency_key (O-AC24)", async () => {
        const body = { contract_type_id: ID, contract_number: "K-1", start_date: "2026-12-22", idempotency_key: KEY };
        vi.mocked(fns.organizationCreateContractFn).mockResolvedValueOnce(ok({ id: ID }));
        await organizationService.createContract(ID, body as never);
        expect(vi.mocked(fns.organizationCreateContractFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body } }]]);
    });

    it("contract type create, update, and delete use their own calls (O-AC22, O-AC23)", async () => {
        vi.mocked(fns.organizationCreateContractTypeFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.organizationUpdateContractTypeFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.organizationDeleteContractTypeFn).mockResolvedValueOnce(ok(null));
        await organizationService.createContractType({ name: "PKWT", category: "FIXED_TERM" } as never);
        await organizationService.updateContractType(ID, { active: false });
        await organizationService.deleteContractType(ID);
        expect(vi.mocked(fns.organizationCreateContractTypeFn).mock.calls).toEqual([[{ data: { body: { name: "PKWT", category: "FIXED_TERM" } } }]]);
        expect(vi.mocked(fns.organizationUpdateContractTypeFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { active: false } } }]]);
        expect(vi.mocked(fns.organizationDeleteContractTypeFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("deleteContractType throws 409 for a type in use (O-AC23)", async () => {
        vi.mocked(fns.organizationDeleteContractTypeFn).mockResolvedValueOnce(fail(409, "Jenis kontrak dipakai"));
        const error = await organizationService.deleteContractType(ID).catch((e: unknown) => e);
        expect((error as ApiClientError).status).toBe(409);
    });
});
