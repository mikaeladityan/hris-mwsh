import { skipToken } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/organization/contract-type-import/import.service", () => ({ getImportStatus: vi.fn() }));

import { contractTypeImportQueries } from "@/features/organization/contract-type-import/import.queries";
import * as importService from "@/features/organization/contract-type-import/import.service";

afterEach(() => vi.resetAllMocks());
const ID = "11111111-1111-4111-8111-111111111111";

describe("contractTypeImportQueries.status", () => {
  it("keys the query by scope and import id", () => {
    expect(contractTypeImportQueries.status("acc-1", ID).queryKey).toEqual([
      "organization.contract-type-import",
      "acc-1",
      "status",
      ID,
    ]);
  });

  it("uses skipToken without an import id (FD10)", () => {
    expect(contractTypeImportQueries.status("acc-1", null).queryFn).toBe(skipToken);
  });

  it("reads the status of the id and does not retry", async () => {
    vi.mocked(importService.getImportStatus).mockResolvedValueOnce({ state: "active" } as never);
    const options = contractTypeImportQueries.status("acc-1", ID);
    await (options.queryFn as () => Promise<unknown>)();
    expect(vi.mocked(importService.getImportStatus).mock.calls).toEqual([[ID]]);
    expect(options.retry).toBe(false);
  });

  it("polls every second and stops at completed, failed, 401, 403, 429 (FS08)", () => {
    const interval = contractTypeImportQueries.status("acc-1", ID).refetchInterval as (query: {
      state: { data?: { state: string }; error: unknown };
    }) => number | false;
    expect(interval({ state: { data: { state: "queued" }, error: null } })).toBe(1000);
    expect(interval({ state: { data: { state: "completed" }, error: null } })).toBe(false);
    expect(interval({ state: { data: { state: "failed" }, error: null } })).toBe(false);
    for (const status of [401, 403, 429]) {
      expect(interval({ state: { data: undefined, error: new ApiClientError(status, "x") } })).toBe(false);
    }
  });
});
