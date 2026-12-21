import { describe, expect, it } from "vitest";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";

describe("classifyMutationOutcome", () => {
  it("classifies typed lost answers as uncertain", () => {
    expect(classifyMutationOutcome(new ApiOutcomeUnknownError("network", new TypeError("Failed to fetch")))).toBe(
      "uncertain",
    );
  });

  it.each([new TypeError("response mapping failed"), new Error("unexpected client failure")])(
    "classifies untyped errors as uncertain",
    (error) => {
      expect(classifyMutationOutcome(error)).toBe("uncertain");
    },
  );

  it.each([
    [400, null],
    [500, null],
    [502, { message: "Bad gateway" }],
    [500, { code: "INTERNAL_SERVER_ERROR", message: "Server error" }],
  ])("classifies %i responses without a usable domain failure as uncertain", (status, body) => {
    expect(classifyMutationOutcome(new ApiClientError(status, "Request gagal", body))).toBe("uncertain");
  });

  it("classifies a 5xx domain error as a confirmed failure", () => {
    expect(
      classifyMutationOutcome(
        new ApiClientError(503, "Layanan belum tersedia", {
          code: "SERVICE_UNAVAILABLE",
          message: "Layanan belum tersedia",
        }),
      ),
    ).toBe("failure");
  });

  it("classifies a 4xx response with an error body as a confirmed failure", () => {
    expect(
      classifyMutationOutcome(
        new ApiClientError(422, "Data tidak valid", {
          code: "VALIDATION_ERROR",
          message: "Data tidak valid",
          details: [{ path: "reference", message: "Wajib diisi" }],
        }),
      ),
    ).toBe("failure");
  });
});
