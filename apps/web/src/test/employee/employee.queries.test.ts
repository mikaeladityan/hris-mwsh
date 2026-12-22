import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/employee/employee.service", () => ({
    list: vi.fn(),
    detail: vi.fn(),
    statusHistory: vi.fn(),
    formConfig: vi.fn(),
    create: vi.fn(),
    update: vi.fn(),
    changeStatus: vi.fn(),
}));

import * as employeeService from "@/features/employee/employee.service";
import { EMPLOYEE_KEY, EMPLOYEE_LIST_STALE_TIME, employeeQueries } from "@/features/employee/employee.queries";

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";

describe("employeeQueries keys (FD05, FA06)", () => {
    it("keeps the root constant", () => {
        expect(EMPLOYEE_KEY).toEqual(["employee"]);
    });

    it("every key nests under the root and carries the account scope (FS02)", () => {
        for (const options of [
            employeeQueries.list("a1", {}),
            employeeQueries.detail("a1", ID),
            employeeQueries.statusHistory("a1", ID),
            employeeQueries.formConfig("a1"),
        ]) {
            expect(options.queryKey.slice(0, 2)).toEqual([...EMPLOYEE_KEY, "a1"]);
        }
    });

    it("a different filter, page, or account gives a different list key (E-AC34)", () => {
        const base = employeeQueries.list("a1", { page: 1 }).queryKey;
        expect(employeeQueries.list("a1", { page: 2 }).queryKey).not.toEqual(base);
        expect(employeeQueries.list("a1", { page: 1, status: "ACTIVE" }).queryKey).not.toEqual(base);
        expect(employeeQueries.list("a2", { page: 1 }).queryKey).not.toEqual(base);
    });

    it("detail and status history of one id do not share a key", () => {
        expect(employeeQueries.detail("a1", ID).queryKey).not.toEqual(employeeQueries.statusHistory("a1", ID).queryKey);
    });
});

describe("employeeQueries staleTime (employee/ui.md List mode)", () => {
    it("the list and the detail reads use 30 s", () => {
        expect(EMPLOYEE_LIST_STALE_TIME).toBe(30_000);
        expect(employeeQueries.list("a1", {}).staleTime).toBe(30_000);
        expect(employeeQueries.detail("a1", ID).staleTime).toBe(30_000);
        expect(employeeQueries.statusHistory("a1", ID).staleTime).toBe(30_000);
    });
});

describe("employeeQueries queryFn", () => {
    it("the list queryFn calls the service with the same params", async () => {
        vi.mocked(employeeService.list).mockResolvedValueOnce({ items: [], total: 0, page: 1, take: 25, query: {} });
        const options = employeeQueries.list("a1", { page: 3, take: 25 });
        await (options.queryFn as () => Promise<unknown>)();
        expect(vi.mocked(employeeService.list).mock.calls).toEqual([[{ page: 3, take: 25 }]]);
    });
});
