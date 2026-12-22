import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/settings/master-data/master-data.functions", () => ({
    companyListFn: vi.fn(),
    companyCreateFn: vi.fn(),
    companyUpdateFn: vi.fn(),
    companyDeleteFn: vi.fn(),
    locationListFn: vi.fn(),
    locationCreateFn: vi.fn(),
    locationUpdateFn: vi.fn(),
    locationDeleteFn: vi.fn(),
    referenceItemListFn: vi.fn(),
    referenceItemCreateFn: vi.fn(),
    referenceItemUpdateFn: vi.fn(),
    referenceItemDeleteFn: vi.fn(),
}));

import * as fns from "@/features/settings/master-data/master-data.functions";
import * as masterDataService from "@/features/settings/master-data/master-data.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string) => ({ ok: false, status, message }) as never;
afterEach(() => vi.resetAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const COMPANY_ID = "33333333-3333-4333-8333-333333333333";
const TYPE_ID = "44444444-4444-4444-8444-444444444444";
const REQUEST_KEY = "22222222-2222-4222-8222-222222222222";

describe("masterDataService companies", () => {
    it("listCompanies sends search, active, page and take", async () => {
        vi.mocked(fns.companyListFn).mockResolvedValueOnce(ok({ items: [] }));
        await masterDataService.listCompanies({ search: "a", active: true, page: 1, take: 50 });
        expect(vi.mocked(fns.companyListFn).mock.calls).toEqual([[{ data: { query: { search: "a", active: true, page: 1, take: 50 } } }]]);
    });

    it("createCompany sends the body with its idempotency_key", async () => {
        vi.mocked(fns.companyCreateFn).mockResolvedValueOnce(ok({ id: ID }));
        const body = { code: "C1", legal_name: "Company One", idempotency_key: REQUEST_KEY };
        await masterDataService.createCompany(body);
        expect(vi.mocked(fns.companyCreateFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("updateCompany sends the id and the body", async () => {
        vi.mocked(fns.companyUpdateFn).mockResolvedValueOnce(ok({ id: ID }));
        await masterDataService.updateCompany(ID, { active: false });
        expect(vi.mocked(fns.companyUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { active: false } } }]]);
    });

    it("removeCompany sends the id and resolves with no value for 204", async () => {
        vi.mocked(fns.companyDeleteFn).mockResolvedValueOnce(ok(null));
        await expect(masterDataService.removeCompany(ID)).resolves.toBeUndefined();
        expect(vi.mocked(fns.companyDeleteFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("removeCompany throws ApiClientError 409 for a company in use", async () => {
        vi.mocked(fns.companyDeleteFn).mockResolvedValueOnce(fail(409, "Masih dipakai"));
        await expect(masterDataService.removeCompany(ID)).rejects.toMatchObject({ status: 409 });
    });
});

describe("masterDataService locations", () => {
    it("listLocations sends company_id, search and active", async () => {
        vi.mocked(fns.locationListFn).mockResolvedValueOnce(ok({ items: [] }));
        await masterDataService.listLocations({ company_id: COMPANY_ID, search: "s", active: true, page: 1, take: 50 });
        expect(vi.mocked(fns.locationListFn).mock.calls).toEqual([
            [{ data: { query: { company_id: COMPANY_ID, search: "s", active: true, page: 1, take: 50 } } }],
        ]);
    });

    it("createLocation sends the body with its idempotency_key", async () => {
        vi.mocked(fns.locationCreateFn).mockResolvedValueOnce(ok({ id: ID }));
        const body = { company_id: COMPANY_ID, code: "L1", name: "Site", location_type_id: TYPE_ID, time_zone: "Asia/Jakarta", idempotency_key: REQUEST_KEY };
        await masterDataService.createLocation(body);
        expect(vi.mocked(fns.locationCreateFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("updateLocation and removeLocation send the id", async () => {
        vi.mocked(fns.locationUpdateFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.locationDeleteFn).mockResolvedValueOnce(ok(null));
        await masterDataService.updateLocation(ID, { name: "New" });
        await masterDataService.removeLocation(ID);
        expect(vi.mocked(fns.locationUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { name: "New" } } }]]);
        expect(vi.mocked(fns.locationDeleteFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });
});

describe("masterDataService reference items", () => {
    it("listItems sends the kind as a path param and the filters", async () => {
        vi.mocked(fns.referenceItemListFn).mockResolvedValueOnce(ok({ items: [] }));
        await masterDataService.listItems("location_type", { search: "s", active: true, page: 1, take: 50 });
        expect(vi.mocked(fns.referenceItemListFn).mock.calls).toEqual([
            [{ data: { params: { kind: "location_type" }, query: { search: "s", active: true, page: 1, take: 50 } } }],
        ]);
    });

    it("createItem sends the kind and the body", async () => {
        vi.mocked(fns.referenceItemCreateFn).mockResolvedValueOnce(ok({ id: ID }));
        const body = { code: "T1", name: "Tetap", sort_order: 1, idempotency_key: REQUEST_KEY };
        await masterDataService.createItem("employee_type", body);
        expect(vi.mocked(fns.referenceItemCreateFn).mock.calls).toEqual([
            [{ data: { params: { kind: "employee_type" }, body } }],
        ]);
    });

    it("updateItem and removeItem send the kind and the id", async () => {
        vi.mocked(fns.referenceItemUpdateFn).mockResolvedValueOnce(ok({ id: ID }));
        vi.mocked(fns.referenceItemDeleteFn).mockResolvedValueOnce(ok(null));
        await masterDataService.updateItem("employee_type", ID, { sort_order: 2 });
        await masterDataService.removeItem("employee_type", ID);
        expect(vi.mocked(fns.referenceItemUpdateFn).mock.calls).toEqual([
            [{ data: { params: { kind: "employee_type", id: ID }, body: { sort_order: 2 } } }],
        ]);
        expect(vi.mocked(fns.referenceItemDeleteFn).mock.calls).toEqual([
            [{ data: { params: { kind: "employee_type", id: ID } } }],
        ]);
    });
});
