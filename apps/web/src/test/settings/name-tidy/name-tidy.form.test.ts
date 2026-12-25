import { describe, expect, it } from "vitest";
import { ApiClientError } from "@/lib/api-error";
import {
    NAME_TIDY_KEY,
    NameTidyPageFormSchema,
    formatNameTidySummary,
    nameTidyFormDefaults,
    parseNameTidyValue,
    splitNameTidyIssues,
    toNameTidyBody,
} from "@/features/settings/name-tidy/name-tidy.form";

const VALID = { fixed_words: "bin\nbinti", short_capitals_max_letters: "3", effective_from: "2026-12-30", reason: "Tambah kata" };

const issuesOf = (values: Partial<typeof VALID>) => {
    const result = NameTidyPageFormSchema.safeParse({ ...VALID, ...values });
    return result.success ? [] : result.error.issues.map((issue) => `${issue.path.join(".")}: ${issue.message}`);
};

describe("name tidy form: lines and words (AC176)", () => {
    it("uses the parameter key of the catalog", () => {
        expect(NAME_TIDY_KEY).toBe("name_tidy.rules");
    });

    it("turns stored words into one word per line, in the stored order", () => {
        const defaults = nameTidyFormDefaults({ fixed_words: ["van", "bin", "al"], short_capitals_max_letters: 3 }, "2026-12-30");

        expect(defaults).toEqual({ fixed_words: "van\nbin\nal", short_capitals_max_letters: "3", effective_from: "2026-12-30", reason: "" });
    });

    it("starts empty when no value exists", () => {
        expect(nameTidyFormDefaults(null, "2026-12-30")).toEqual({
            fixed_words: "",
            short_capitals_max_letters: "3",
            effective_from: "2026-12-30",
            reason: "",
        });
    });

    it("trims lines, drops blank lines, and keeps the typed order in the request body", () => {
        const body = toNameTidyBody({ ...VALID, fixed_words: "  bin \n\n\r\nMcDonald\n  \nSE" });

        expect(body).toEqual({
            scope_level: "global",
            scope_id: null,
            value: { fixed_words: ["bin", "McDonald", "SE"], short_capitals_max_letters: 3 },
            effective_from: "2026-12-30",
            reason: "Tambah kata",
        });
        expect("idempotency_key" in body).toBe(false);
    });

    it("accepts an empty word list (a valid value)", () => {
        expect(issuesOf({ fixed_words: "" })).toEqual([]);
        expect(toNameTidyBody({ ...VALID, fixed_words: "" }).value).toEqual({ fixed_words: [], short_capitals_max_letters: 3 });
    });

    it("reports a space, a no-break space, and a zero-width space with the line number", () => {
        expect(issuesOf({ fixed_words: "ok\ndua kata" })).toEqual(["fixed_words: Baris 2: tulis satu kata tanpa spasi."]);
        expect(issuesOf({ fixed_words: "dua\u00A0kata" })).toEqual(["fixed_words: Baris 1: tulis satu kata tanpa spasi."]);
        expect(issuesOf({ fixed_words: "a\n\nb\u200Bc" })).toEqual(["fixed_words: Baris 3: tulis satu kata tanpa spasi."]);
    });

    it("reports a word of 31 letters", () => {
        expect(issuesOf({ fixed_words: "a".repeat(31) })).toEqual(["fixed_words: Baris 1: kata terlalu panjang (maksimal 30 huruf)."]);
        expect(issuesOf({ fixed_words: "a".repeat(30) })).toEqual([]);
    });

    it("reports a duplicate by the shared match key: İ and i", () => {
        expect(issuesOf({ fixed_words: "İ\ni" })).toEqual(["fixed_words: Baris 2: kata ini sudah ada di baris 1."]);
        expect(issuesOf({ fixed_words: "SE\nbin\nse" })).toEqual(["fixed_words: Baris 3: kata ini sudah ada di baris 1."]);
    });

    it("reports a list of 201 words", () => {
        const words = Array.from({ length: 201 }, (_, i) => `w${i}`).join("\n");

        expect(issuesOf({ fixed_words: words })).toEqual(["fixed_words: Daftar terlalu panjang (maksimal 200 kata)."]);
    });

    it("refuses a number outside 0 to 10 and a non-number, and takes the bounds", () => {
        for (const bad of ["11", "-1", "", "3.5", "abc", "003"]) {
            expect(issuesOf({ short_capitals_max_letters: bad })).toEqual(["short_capitals_max_letters: Isi angka 0 sampai 10."]);
        }
        for (const good of ["0", "10", "03"]) expect(issuesOf({ short_capitals_max_letters: good })).toEqual([]);
    });

    it("requires a reason and a real date", () => {
        expect(issuesOf({ reason: "" })).toEqual(["reason: Alasan wajib diisi"]);
        expect(issuesOf({ effective_from: "2026-13-40" })).toEqual(["effective_from: Tanggal tidak valid"]);
    });
});

describe("parseNameTidyValue and the summary text (AC169)", () => {
    it("accepts the bounds: 200 words, 30 letters, limit 0 and 10, and SE with se (the loader keeps the first)", () => {
        const words = Array.from({ length: 200 }, (_, i) => `w${i}`);

        expect(parseNameTidyValue({ fixed_words: words, short_capitals_max_letters: 10 })).not.toBeNull();
        expect(parseNameTidyValue({ fixed_words: ["a".repeat(30), "SE", "se"], short_capitals_max_letters: 0 })).not.toBeNull();
    });

    it("reads a valid value", () => {
        expect(parseNameTidyValue({ fixed_words: ["bin"], short_capitals_max_letters: 3 })).toEqual({
            fixed_words: ["bin"],
            short_capitals_max_letters: 3,
        });
    });

    it.each([
        null,
        [],
        { fixed_words: ["bin"] },
        { fixed_words: "bin", short_capitals_max_letters: 3 },
        { fixed_words: [1], short_capitals_max_letters: 3 },
        { fixed_words: [], short_capitals_max_letters: "3" },
        { fixed_words: [], short_capitals_max_letters: 3, extra: 1 },
        // ntfe-r1 s1-F1: the stored value must meet the bounds of the parameter schema.
        { fixed_words: [], short_capitals_max_letters: 11 },
        { fixed_words: [], short_capitals_max_letters: -1 },
        { fixed_words: ["dua kata"], short_capitals_max_letters: 3 },
        { fixed_words: ["dua\u00A0kata"], short_capitals_max_letters: 3 },
        { fixed_words: ["a\u200Bb"], short_capitals_max_letters: 3 },
        { fixed_words: [""], short_capitals_max_letters: 3 },
        { fixed_words: ["a".repeat(31)], short_capitals_max_letters: 3 },
        { fixed_words: ["bin", "bin"], short_capitals_max_letters: 3 },
        { fixed_words: Array.from({ length: 201 }, (_, i) => `w${i}`), short_capitals_max_letters: 3 },
    ])("gives null for a value that breaks the shape: %j", (value) => {
        expect(parseNameTidyValue(value)).toBeNull();
    });

    it("lists five words in full", () => {
        expect(formatNameTidySummary({ fixed_words: ["bin", "binti", "van", "de", "al"], short_capitals_max_letters: 3 })).toEqual({
            words: "5 kata pengecualian (bin, binti, van, de, al)",
            limit: "Huruf kapital pendek: 3",
        });
    });

    it("lists the first 10 words and says how many more", () => {
        const fixed_words = Array.from({ length: 13 }, (_, i) => `k${i + 1}`);

        expect(formatNameTidySummary({ fixed_words, short_capitals_max_letters: 0 }).words).toBe(
            "13 kata pengecualian (k1, k2, k3, k4, k5, k6, k7, k8, k9, k10 dan 3 lainnya)",
        );
    });

    it("says there is no word for an empty list", () => {
        expect(formatNameTidySummary({ fixed_words: [], short_capitals_max_letters: 3 }).words).toBe("Tidak ada kata pengecualian");
    });
});

describe("splitNameTidyIssues (422 on the value maps to fields)", () => {
    const error = (details: unknown, status = 422) => new ApiClientError(status, "x", { details });

    it("maps a word-list index to the line of the word as typed", () => {
        const result = splitNameTidyIssues(error([{ path: ["value", "fixed_words", 1], message: "tidak boleh berisi spasi" }]), [1, 4]);

        expect(result).toEqual({ fields: [{ name: "fixed_words", message: "Baris 4: tidak boleh berisi spasi" }], form: [] });
    });

    it("falls back to index + 1 without a line map", () => {
        const result = splitNameTidyIssues(error([{ path: ["value", "fixed_words", 0], message: "terlalu panjang" }]));

        expect(result?.fields).toEqual([{ name: "fixed_words", message: "Baris 1: terlalu panjang" }]);
    });

    it("maps the number, the date, and the reason to their fields", () => {
        const result = splitNameTidyIssues(
            error([
                { path: ["value", "short_capitals_max_letters"], message: "harus 0 sampai 10" },
                { path: ["effective_from"], message: "terlalu awal" },
                { path: ["reason"], message: "wajib" },
            ]),
        );

        expect(result?.fields.map((field) => field.name)).toEqual(["short_capitals_max_letters", "effective_from", "reason"]);
    });

    // ntfe-r1 s1-F2: the Check hook gives the location `value` and names the property in the message.
    it("maps a message that names fixed_words[0] on `value` to the field and the typed line", () => {
        const result = splitNameTidyIssues(error([{ path: ["value"], message: "fixed_words[0]: tidak boleh berisi spasi" }]), [2, 3]);

        expect(result).toEqual({ fields: [{ name: "fixed_words", message: "Baris 2: fixed_words[0]: tidak boleh berisi spasi" }], form: [] });
    });

    it("maps a message that names a property without an index, also with the path as a string", () => {
        const byMessage = splitNameTidyIssues(error([{ path: "value", message: "short_capitals_max_letters harus 0 sampai 10" }]));
        const byString = splitNameTidyIssues(error([{ path: "value.fixed_words[1]", message: "terlalu panjang" }]), [1, 4]);

        expect(byMessage).toEqual({ fields: [{ name: "short_capitals_max_letters", message: "short_capitals_max_letters harus 0 sampai 10" }], form: [] });
        expect(byString?.fields).toEqual([{ name: "fixed_words", message: "Baris 4: terlalu panjang" }]);
    });

    it("puts an issue on `value` without a field in the form message", () => {
        expect(splitNameTidyIssues(error([{ path: ["value"], message: "nilai tidak sesuai aturan" }]))).toEqual({
            fields: [],
            form: ["nilai tidak sesuai aturan"],
        });
    });

    it("gives null for another status or a body without issues", () => {
        expect(splitNameTidyIssues(error([{ path: ["reason"], message: "x" }], 500))).toBeNull();
        expect(splitNameTidyIssues(new ApiClientError(422, "x", {}))).toBeNull();
        expect(splitNameTidyIssues(new Error("x"))).toBeNull();
    });
});
