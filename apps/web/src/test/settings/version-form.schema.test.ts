import { describe, expect, it } from "vitest";
import { createVersionFormSchema, toVersionRequest, type VersionFormValues } from "@/features/settings/parameter/version-form.schema";

const SCHEMA = { type: "integer", minimum: 1, maximum: 10 };
const GUID = "5f1d6a8e-1a2b-4c3d-8e4f-5a6b7c8d9e0f";

const values = (patch: Partial<VersionFormValues> = {}): VersionFormValues => ({
    scope_level: "company",
    scope_id: GUID,
    value: "5",
    effective_from: "2027-04-01",
    reason: "Penyesuaian kebijakan",
    ...patch,
});

const issuesOf = (patch: Partial<VersionFormValues>) => {
    const result = createVersionFormSchema(SCHEMA).safeParse(values(patch));
    return result.success ? [] : result.error.issues.map((issue) => [issue.path.join("."), issue.message]);
};

describe("version form schema", () => {
    it("accepts a complete form; the browser leaves the limits to the server (AC3)", () => {
        expect(issuesOf({})).toEqual([]);
        expect(issuesOf({ value: "11" })).toEqual([]);
    });

    it("requires a reason (AC26)", () => {
        expect(issuesOf({ reason: "" })).toEqual([["reason", "Alasan wajib diisi"]]);
    });

    it("requires a target for every level except Global, and no target for Global", () => {
        expect(issuesOf({ scope_id: "" })).toEqual([["scope_id", "Pilih target"]]);
        expect(issuesOf({ scope_level: "global", scope_id: GUID })).toEqual([["scope_id", "Level Global tidak memakai target"]]);
        expect(issuesOf({ scope_level: "global", scope_id: "" })).toEqual([]);
    });

    it("puts a value issue on the value path", () => {
        expect(issuesOf({ value: "" })).toEqual([["value", "Nilai wajib diisi"]]);
    });
});

describe("toVersionRequest", () => {
    it("converts the text of a number and the empty target of Global", () => {
        expect(toVersionRequest(values(), SCHEMA)).toEqual({
            scope_level: "company",
            scope_id: GUID,
            value: 5,
            effective_from: "2027-04-01",
            reason: "Penyesuaian kebijakan",
        });
        expect(toVersionRequest(values({ scope_level: "global", scope_id: "" }), SCHEMA).scope_id).toBeNull();
    });
});
