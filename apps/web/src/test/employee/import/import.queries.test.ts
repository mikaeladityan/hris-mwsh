import { describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import {
    EMPLOYEE_IMPORT_KEY,
    EMPLOYEE_IMPORT_LIST_STALE_TIME,
    EMPLOYEE_IMPORT_POLL_STATUSES,
    employeeImportQueries,
} from "@/features/employee/import/import.queries";
import * as importService from "@/features/employee/import/import.service";

vi.mock("@/features/employee/import/import.service", () => ({
    config: vi.fn(),
    listBatches: vi.fn(),
    detail: vi.fn(),
    rows: vi.fn(),
}));

const SCOPE = "acc-1";
const ID = "3f9a12bc-0d4e-4b7a-9c1e-5a6b7c8d9e0f";

type BatchStatus = ResponseEmployeeImportBatchDTO["status"];

/** The `refetchInterval` of the detail query, run with a state that holds a batch of `status`. */
const intervalFor = (status: BatchStatus | undefined, error: unknown = null) => {
    const options = employeeImportQueries.detail(SCOPE, ID);
    const refetchInterval = options.refetchInterval as (query: { state: { data?: { status: BatchStatus }; error: unknown } }) => number | false;
    return refetchInterval({ state: { data: status ? { status } : undefined, error } });
};

describe("keys nest under the import root and carry the account (FS02, FD05)", () => {
    it("the root is one constant", () => {
        expect(EMPLOYEE_IMPORT_KEY).toEqual(["employee.import"]);
    });

    it.each([
        ["config", employeeImportQueries.config(SCOPE).queryKey],
        ["list", employeeImportQueries.list(SCOPE, {}).queryKey],
        ["detail", employeeImportQueries.detail(SCOPE, ID).queryKey],
        ["rows", employeeImportQueries.rows(SCOPE, ID, {}, false).queryKey],
    ])("%s key starts with the root and the account", (_name, key) => {
        expect(key.slice(0, 2)).toEqual([...EMPLOYEE_IMPORT_KEY, SCOPE]);
    });

    it("another account never shares a key", () => {
        expect(employeeImportQueries.list("acc-2", {}).queryKey).not.toEqual(employeeImportQueries.list(SCOPE, {}).queryKey);
    });

    it("the list and rows params split the keys", () => {
        expect(employeeImportQueries.list(SCOPE, { page: 2 }).queryKey).not.toEqual(employeeImportQueries.list(SCOPE, { page: 3 }).queryKey);
        expect(employeeImportQueries.rows(SCOPE, ID, { state: "error" }, false).queryKey).not.toEqual(
            employeeImportQueries.rows(SCOPE, ID, { state: "ready" }, false).queryKey,
        );
    });
});

describe("list mode and staleTime (ui.md: paged 25)", () => {
    it("the list is stale after 30 s and calls the service with the params", async () => {
        vi.mocked(importService.listBatches).mockResolvedValue({ items: [], total: 0 } as never);
        const options = employeeImportQueries.list(SCOPE, { page: 2, take: 25 });
        expect(options.staleTime).toBe(EMPLOYEE_IMPORT_LIST_STALE_TIME);
        expect(EMPLOYEE_IMPORT_LIST_STALE_TIME).toBe(30_000);
        await (options.queryFn as () => Promise<unknown>)();
        expect(vi.mocked(importService.listBatches).mock.calls).toEqual([[{ page: 2, take: 25 }]]);
    });

    it("the rows are stale after 30 s, and at once while the batch is PUBLISHING", () => {
        expect(employeeImportQueries.rows(SCOPE, ID, {}, false).staleTime).toBe(30_000);
        expect(employeeImportQueries.rows(SCOPE, ID, {}, true).staleTime).toBe(0);
    });

    it("the rows key does not change with the publishing flag", () => {
        expect(employeeImportQueries.rows(SCOPE, ID, {}, true).queryKey).toEqual(employeeImportQueries.rows(SCOPE, ID, {}, false).queryKey);
    });

    it("rows and detail call the service with the id", async () => {
        vi.mocked(importService.rows).mockResolvedValue({ items: [], total: 0 } as never);
        vi.mocked(importService.detail).mockResolvedValue({ id: ID } as never);
        await (employeeImportQueries.rows(SCOPE, ID, { state: "warning" }, false).queryFn as () => Promise<unknown>)();
        await (employeeImportQueries.detail(SCOPE, ID).queryFn as () => Promise<unknown>)();
        expect(vi.mocked(importService.rows).mock.calls).toEqual([[ID, { state: "warning" }]]);
        expect(vi.mocked(importService.detail).mock.calls).toEqual([[ID]]);
    });
});

describe("the detail polls through import-status-poll (BR40, FS08)", () => {
    it("polls every second while the batch is APPROVED or PUBLISHING", () => {
        expect(EMPLOYEE_IMPORT_POLL_STATUSES).toEqual(["APPROVED", "PUBLISHING"]);
        expect(intervalFor("APPROVED")).toBe(1000);
        expect(intervalFor("PUBLISHING")).toBe(1000);
    });

    it.each(["STAGED", "SUBMITTED", "PUBLISHED", "REJECTED", "CANCELLED", "FAILED", "EXPIRED"] as const)("stops on %s", (status) => {
        expect(intervalFor(status)).toBe(false);
    });

    it.each([401, 403, 404, 429])("stops on a %s answer", (status) => {
        expect(intervalFor("PUBLISHING", new ApiClientError(status, "x"))).toBe(false);
    });

    it("keeps polling on a 5xx answer", () => {
        expect(intervalFor("PUBLISHING", new ApiClientError(502, "x"))).toBe(1000);
    });
});
