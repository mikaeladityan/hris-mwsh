import { skipToken } from "@tanstack/react-query";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api-error";

vi.mock("@/features/settings/master-data/import/import.service", () => ({ getImportStatus: vi.fn() }));

import { settingsImportQueries } from "@/features/settings/master-data/import/import.queries";
import * as importService from "@/features/settings/master-data/import/import.service";

afterEach(() => vi.resetAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";

describe("settingsImportQueries.status", () => {
  it("keys the query by scope, list, and import id", () => {
    expect(settingsImportQueries.status("acc-1", "locations", ID).queryKey).toEqual([
      "settings.master-data-import",
      "acc-1",
      "status",
      "locations",
      ID,
    ]);
  });

  it("uses skipToken without an import id (FD10)", () => {
    expect(settingsImportQueries.status("acc-1", "locations", null).queryFn).toBe(skipToken);
  });

  it("reads the status of the list and the id", async () => {
    vi.mocked(importService.getImportStatus).mockResolvedValueOnce({ state: "active" } as never);
    const options = settingsImportQueries.status("acc-1", "locations", ID);
    const queryFn = options.queryFn as () => Promise<unknown>;
    await queryFn();
    expect(vi.mocked(importService.getImportStatus).mock.calls).toEqual([["locations", ID]]);
  });

  it("does not retry the status read", () => {
    expect(settingsImportQueries.status("acc-1", "locations", ID).retry).toBe(false);
  });

  it("polls through importStatusPollInterval: every second, stop at completed, failed, 401, 403, 429 (FS08)", () => {
    const interval = settingsImportQueries.status("acc-1", "locations", ID).refetchInterval as (query: {
      state: { data?: { state: string }; error: unknown };
    }) => number | false;
    expect(interval({ state: { data: { state: "active" }, error: null } })).toBe(1000);
    expect(interval({ state: { data: { state: "completed" }, error: null } })).toBe(false);
    expect(interval({ state: { data: { state: "failed" }, error: null } })).toBe(false);
    for (const status of [401, 403, 429]) {
      expect(interval({ state: { data: undefined, error: new ApiClientError(status, "x") } })).toBe(false);
    }
  });
});
