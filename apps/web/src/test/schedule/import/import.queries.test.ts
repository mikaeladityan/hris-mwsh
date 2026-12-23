import { skipToken } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { assignmentImportQueries } from "@/features/schedule/import/import.queries";
import { SCHEDULE_KEY } from "@/features/schedule/schedule.queries";
import { ApiClientError } from "@/lib/api-error";
import { importStatusPollInterval } from "@/lib/import-status-poll";

const ID = "11111111-1111-4111-8111-111111111111";
const SCOPE = "account-1";
type PollState = Parameters<typeof importStatusPollInterval>[0];

describe("assignmentImportQueries (AC102)", () => {
  it("every key nests under the schedule root and carries the account scope (FS02)", () => {
    for (const key of [assignmentImportQueries.config(SCOPE).queryKey, assignmentImportQueries.status(SCOPE, ID).queryKey]) {
      expect(key[0]).toBe(SCHEDULE_KEY[0]);
      expect(key[1]).toBe(SCOPE);
    }
  });

  it("the config is a full read with staleTime 30 s", () => {
    expect(assignmentImportQueries.config(SCOPE).staleTime).toBe(30_000);
  });

  it("the status query does not run without an import_id (skipToken)", () => {
    expect(assignmentImportQueries.status(SCOPE, null).queryFn).toBe(skipToken);
    expect(assignmentImportQueries.status(SCOPE, undefined).queryFn).toBe(skipToken);
    expect(assignmentImportQueries.status(SCOPE, ID).queryFn).not.toBe(skipToken);
  });

  it("the key splits on the import_id", () => {
    expect(assignmentImportQueries.status(SCOPE, ID).queryKey).not.toEqual(assignmentImportQueries.status(SCOPE, null).queryKey);
  });

  const poll = (state: PollState) => {
    const refetchInterval = assignmentImportQueries.status(SCOPE, ID).refetchInterval;
    if (typeof refetchInterval !== "function") throw new Error("refetchInterval must be a function");
    return refetchInterval({ state } as never);
  };

  it("polls every 1,000 ms while the run is queued or active", () => {
    expect(poll({ data: { state: "queued" }, error: null })).toBe(1000);
    expect(poll({ data: { state: "active" }, error: null })).toBe(1000);
    expect(poll({ data: undefined, error: null })).toBe(1000);
  });

  it("stops at completed and failed", () => {
    expect(poll({ data: { state: "completed" }, error: null })).toBe(false);
    expect(poll({ data: { state: "failed" }, error: null })).toBe(false);
  });

  it.each([401, 403, 429])("stops on %s", (status) => {
    expect(poll({ data: undefined, error: new ApiClientError(status, "x") })).toBe(false);
  });

  it("keeps polling on a 5xx", () => {
    expect(poll({ data: undefined, error: new ApiClientError(502, "x") })).toBe(1000);
  });

  it("does not retry a 404 and retries a transient error at most twice", () => {
    const retry = assignmentImportQueries.status(SCOPE, ID).retry;
    if (typeof retry !== "function") throw new Error("retry must be a function");
    expect(retry(0, new ApiClientError(404, "x"))).toBe(false);
    expect(retry(0, new ApiClientError(502, "x"))).toBe(true);
    expect(retry(2, new ApiClientError(502, "x"))).toBe(false);
  });
});
