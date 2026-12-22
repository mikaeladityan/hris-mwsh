import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/employee/employee.functions", () => ({
    employeeListFn: vi.fn(),
    employeeCreateFn: vi.fn(),
    employeeDetailFn: vi.fn(),
    employeeUpdateFn: vi.fn(),
    employeeChangeStatusFn: vi.fn(),
    employeeStatusHistoryFn: vi.fn(),
    employeeFormConfigFn: vi.fn(),
    employeeSensitiveFn: vi.fn(),
    employeeSetAccountEmailFn: vi.fn(),
}));

import { ApiClientError } from "@/lib/api-error";
import * as fns from "@/features/employee/employee.functions";
import * as employeeService from "@/features/employee/employee.service";

const ok = (data: unknown) => ({ ok: true, data }) as never;
const fail = (status: number, message: string, body?: unknown) => ({ ok: false, status, message, body }) as never;

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";
const COMPANY = "22222222-2222-4222-8222-222222222222";
const KEY = "33333333-3333-4333-8333-333333333333";

describe("employeeService (E-AC24, E-AC34: list)", () => {
    it("list sends the URL filters as the contract query and returns the page", async () => {
        const page = { items: [], total: 0, page: 2, take: 25, query: {} };
        vi.mocked(fns.employeeListFn).mockResolvedValueOnce(ok(page));

        const result = await employeeService.list({ search: "budi", status: "ACTIVE", company_id: COMPANY, page: 2, take: 25, sortOrder: "desc" });

        expect(vi.mocked(fns.employeeListFn).mock.calls).toEqual([
            [
                {
                    data: {
                        query: {
                            search: "budi",
                            company_id: COMPANY,
                            status: "ACTIVE",
                            division_id: undefined,
                            location_id: undefined,
                            page: 2,
                            take: 25,
                            sortBy: undefined,
                            sortOrder: "desc",
                        },
                    },
                },
            ],
        ]);
        expect(result).toBe(page);
    });

    it("list throws ApiClientError with the status of a refused call (E-AC24 scope, 403)", async () => {
        vi.mocked(fns.employeeListFn).mockResolvedValueOnce(fail(403, "Forbidden"));
        const error = await employeeService.list({}).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(403);
    });
});

describe("employeeService (E-AC1, E-AC9: reads of one employee)", () => {
    it("detail passes the id as a path param", async () => {
        vi.mocked(fns.employeeDetailFn).mockResolvedValueOnce(ok({ id: ID }));
        await employeeService.detail(ID);
        expect(vi.mocked(fns.employeeDetailFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("detail throws a 404 for an employee outside the company scope (E-AC24)", async () => {
        vi.mocked(fns.employeeDetailFn).mockResolvedValueOnce(fail(404, "Not found"));
        const error = await employeeService.detail(ID).catch((e: unknown) => e);
        expect((error as ApiClientError).status).toBe(404);
    });

    it("statusHistory passes the id as a path param", async () => {
        vi.mocked(fns.employeeStatusHistoryFn).mockResolvedValueOnce(ok({ items: [] }));
        await employeeService.statusHistory(ID);
        expect(vi.mocked(fns.employeeStatusHistoryFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("formConfig sends no input (E-AC14: required marks)", async () => {
        vi.mocked(fns.employeeFormConfigFn).mockResolvedValueOnce(ok({ required_fields: [] }));
        await employeeService.formConfig();
        expect(vi.mocked(fns.employeeFormConfigFn).mock.calls).toEqual([[{ data: {} }]]);
    });
});

describe("employeeService (E-AC11, E-AC43, E-AC33, E-AC8: writes)", () => {
    it("create sends the body with the idempotency_key as given", async () => {
        const body = {
            company_id: COMPANY,
            full_name: "Budi",
            join_date: "2026-12-22",
            email: "budi@example.test",
            division_id: ID,
            position_id: ID,
            location_id: ID,
            employee_type_id: ID,
            work_arrangement_id: ID,
            idempotency_key: KEY,
        };
        vi.mocked(fns.employeeCreateFn).mockResolvedValueOnce(ok({ id: ID }));
        await employeeService.create(body);
        expect(vi.mocked(fns.employeeCreateFn).mock.calls).toEqual([[{ data: { body } }]]);
    });

    it("create throws ApiClientError 409 for a taken email (E-AC12)", async () => {
        vi.mocked(fns.employeeCreateFn).mockResolvedValueOnce(fail(409, "Email sudah dipakai", { code: "CONFLICT" }));
        const error = await employeeService
            .create({ idempotency_key: KEY } as Parameters<typeof employeeService.create>[0])
            .catch((e: unknown) => e);
        expect((error as ApiClientError).status).toBe(409);
    });

    it("update sends the id and the changed fields (E-AC33)", async () => {
        vi.mocked(fns.employeeUpdateFn).mockResolvedValueOnce(ok({ id: ID }));
        await employeeService.update(ID, { phone: null });
        expect(vi.mocked(fns.employeeUpdateFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { phone: null } } }]]);
    });

    it("changeStatus sends the id and the state change (E-AC8)", async () => {
        vi.mocked(fns.employeeChangeStatusFn).mockResolvedValueOnce(ok({ id: ID }));
        await employeeService.changeStatus(ID, { to_status: "SUSPENDED", reason_id: KEY, note: null });
        expect(vi.mocked(fns.employeeChangeStatusFn).mock.calls).toEqual([
            [{ data: { params: { id: ID }, body: { to_status: "SUSPENDED", reason_id: KEY, note: null } } }],
        ]);
    });
});

describe("employeeService (T46: sensitive reveal and account email)", () => {
    it("sensitive calls the reveal function with the id and returns the values", async () => {
        const values = { nik: "3201010101010001", address_id_card: null, address_residential: null };
        vi.mocked(fns.employeeSensitiveFn).mockResolvedValueOnce(ok(values));

        await expect(employeeService.sensitive(ID)).resolves.toEqual(values);
        expect(vi.mocked(fns.employeeSensitiveFn).mock.calls).toEqual([[{ data: { params: { id: ID } } }]]);
    });

    it("sensitive throws ApiClientError with the status for a 403", async () => {
        vi.mocked(fns.employeeSensitiveFn).mockResolvedValueOnce(fail(403, "Tidak punya izin"));

        const error = await employeeService.sensitive(ID).catch((caught: unknown) => caught);
        expect(error).toBeInstanceOf(ApiClientError);
        expect((error as ApiClientError).status).toBe(403);
    });

    it("setAccountEmail sends the id and the body", async () => {
        vi.mocked(fns.employeeSetAccountEmailFn).mockResolvedValueOnce(ok({ id: ID }));

        await employeeService.setAccountEmail(ID, { email: "budi@example.com" });
        expect(vi.mocked(fns.employeeSetAccountEmailFn).mock.calls).toEqual([[{ data: { params: { id: ID }, body: { email: "budi@example.com" } } }]]);
    });

    it("setAccountEmail throws ApiClientError with the status for a 409", async () => {
        vi.mocked(fns.employeeSetAccountEmailFn).mockResolvedValueOnce(fail(409, "Conflict"));

        const error = await employeeService.setAccountEmail(ID, { email: "budi@example.com" }).catch((caught: unknown) => caught);
        expect((error as ApiClientError).status).toBe(409);
    });
});
