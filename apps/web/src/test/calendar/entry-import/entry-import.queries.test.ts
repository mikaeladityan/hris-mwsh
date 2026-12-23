import { skipToken } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { CALENDAR_KEY } from "@/features/calendar/calendar.queries";
import { entryImportQueries } from "@/features/calendar/entry-import.queries";
import { ApiClientError } from "@/lib/api-error";
import { importStatusPollInterval } from "@/lib/import-status-poll";

const ID = "11111111-1111-4111-8111-111111111111";
type PollState = Parameters<typeof importStatusPollInterval>[0];

describe("entryImportQueries (FD10, C-AC86)", () => {
  it("every key nests under the calendar root (FD05)", () => {
    expect(entryImportQueries.config().queryKey[0]).toBe(CALENDAR_KEY[0]);
    expect(entryImportQueries.status(ID).queryKey[0]).toBe(CALENDAR_KEY[0]);
  });

  it("the config is a full read with staleTime 30 s", () => {
    expect(entryImportQueries.config().staleTime).toBe(30_000);
  });

  it("the status query does not run without an import_id (skipToken)", () => {
    expect(entryImportQueries.status(null).queryFn).toBe(skipToken);
    expect(entryImportQueries.status(undefined).queryFn).toBe(skipToken);
    expect(entryImportQueries.status(ID).queryFn).not.toBe(skipToken);
  });

  it("the key splits on the import_id", () => {
    expect(entryImportQueries.status(ID).queryKey).not.toEqual(entryImportQueries.status(null).queryKey);
  });

  const poll = (state: PollState) => {
    const refetchInterval = entryImportQueries.status(ID).refetchInterval;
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
    const retry = entryImportQueries.status(ID).retry;
    if (typeof retry !== "function") throw new Error("retry must be a function");
    expect(retry(0, new ApiClientError(404, "x"))).toBe(false);
    expect(retry(0, new ApiClientError(502, "x"))).toBe(true);
    expect(retry(2, new ApiClientError(502, "x"))).toBe(false);
  });
});
