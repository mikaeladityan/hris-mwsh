import { describe, expect, it } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import { importStatusPollInterval } from "@/lib/import-status-poll";

describe("importStatusPollInterval (AC15, FS08)", () => {
  it("polls every second before the first answer", () => {
    expect(importStatusPollInterval({ data: undefined, error: null })).toBe(1000);
  });

  it.each(["queued", "active"])("polls while the run is %s", (state) => {
    expect(importStatusPollInterval({ data: { state }, error: null })).toBe(1000);
  });

  it.each(["completed", "failed"])("stops when the run is %s", (state) => {
    expect(importStatusPollInterval({ data: { state }, error: null })).toBe(false);
  });

  it.each([401, 403, 429])("stops on a %s answer", (status) => {
    expect(importStatusPollInterval({ data: undefined, error: new ApiClientError(status, "x") })).toBe(false);
  });

  // s19-F2 (BR19): a refusal stops the poll even when an earlier answer said the run is still active.
  it.each([401, 403, 429])("stops on a %s answer after an active status", (status) => {
    expect(importStatusPollInterval({ data: { state: "active" }, error: new ApiClientError(status, "x") })).toBe(false);
  });

  it("keeps polling on a 5xx answer, because the error can pass", () => {
    expect(importStatusPollInterval({ data: { state: "active" }, error: new ApiClientError(503, "x") })).toBe(1000);
  });

  it("keeps polling on an error that is not an API error", () => {
    expect(importStatusPollInterval({ data: undefined, error: new TypeError("network") })).toBe(1000);
  });
});
