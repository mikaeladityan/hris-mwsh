/** @vitest-environment jsdom */
import { describe, expect, it, vi, afterEach } from "vitest";
import { handleApiFormError } from "@/lib/utils/error";
import { ApiClientError } from "@/lib/api-error";
import type { UseFormSetError } from "react-hook-form";

type MeForm = { first_name: string };

describe("Me Error Mapping Logic", () => {
    afterEach(() => vi.clearAllMocks());

    it("handleApiFormError maps ApiClientError correctly", () => {
        const setErrorMock: UseFormSetError<MeForm> = (name, error) => {
            expect(name).toBe("first_name");
            expect(error).toEqual({ type: "server", message: "Nama depan tidak valid" });
        };
        const error = new ApiClientError(400, "Bad Request", {
            details: [{ path: "first_name", message: "Nama depan tidak valid" }]
        });

        const handled = handleApiFormError(error, setErrorMock);

        expect(handled).toBe(true);
    });

    it("handleApiFormError falls back to global if path is empty", () => {
        const setErrorMock: UseFormSetError<MeForm> = () => undefined;
        const unmappedMock = vi.fn();
        const error = new ApiClientError(400, "Bad Request", {
            details: [{ path: "", message: "Something went wrong" }]
        });

        const handled = handleApiFormError(error, setErrorMock, {
            onUnmappedIssue: unmappedMock
        });
        expect(handled).toBe(true);
        expect(unmappedMock).toHaveBeenCalledWith("Something went wrong");
    });
});
