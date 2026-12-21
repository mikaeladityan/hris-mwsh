import { describe, test, expect } from "bun:test";
import { S3Client } from "bun";
import { buildContentDisposition, CONTENT_DISPOSITION_QUERY_LIMIT } from "../../lib/s3.js";

// No mock here: this file checks the real Bun presign limit (encoded header <= 512 characters).
// Dummy credentials and an unreachable endpoint are enough because presign signs offline.
const client = new S3Client({
    bucket: "b",
    region: "ap-southeast-1",
    accessKeyId: "AKIAXXXXXXXX",
    secretAccessKey: "secretsecret",
    endpoint: "https://s3.example.com",
});
const presign = (contentDisposition: string) =>
    client.file("qc/attachment/x.pdf").presign({ method: "GET", expiresIn: 3600, contentDisposition });

const MANDARIN = "200000pcs 清单模板(货代发的, 要加产品图,打印一份纸质版随货, 发货前确认数量和包装要求) (2).pdf";
const LONG_ASCII = `${"a b ".repeat(62)}.pdf`.slice(-255);
// Bun keeps A-Za-z0-9-_.~ raw and counts every other byte as 3 characters.
const queryLength = (header: string) =>
    Array.from(new TextEncoder().encode(header)).reduce((n, b) => n + (/[A-Za-z0-9\-_.~]/.test(String.fromCharCode(b)) ? 1 : 3), 0);
const PREFIX = (d: string) => `${d}; filename*=UTF-8''`;

describe("buildContentDisposition with the real Bun presign", () => {
    test("the limit constant is 512", () => {
        expect(CONTENT_DISPOSITION_QUERY_LIMIT).toBe(512);
    });

    for (const [label, name] of [["a Mandarin name", MANDARIN], ["a 255-character ASCII name with spaces", LONG_ASCII]] as const) {
        for (const disposition of ["inline", "attachment"] as const) {
            test(`Bun signs the ${disposition} header of ${label}`, () => {
                expect(name.length).toBeGreaterThan(50);
                const header = buildContentDisposition(disposition, name, "lampiran");
                expect(queryLength(header)).toBeLessThanOrEqual(CONTENT_DISPOSITION_QUERY_LIMIT);
                expect(header).toStartWith(PREFIX(disposition));
                expect(header).toEndWith(".pdf");
                expect(() => presign(header)).not.toThrow();
            });
        }
    }

    test("the untrimmed Mandarin header is the case Bun rejects", () => {
        const raw = `inline; filename*=UTF-8''${encodeURIComponent(MANDARIN)}`;
        expect(() => presign(raw)).toThrow();
    });
});

describe("buildContentDisposition", () => {
    test("keeps a short name unchanged", () => {
        expect(buildContentDisposition("inline", "sj.pdf", "lampiran")).toBe("inline; filename*=UTF-8''sj.pdf");
    });

    test("percent-encodes the apostrophe, parentheses, and asterisk", () => {
        expect(buildContentDisposition("attachment", "Bu's (final)*.pdf", "lampiran")).toBe(
            "attachment; filename*=UTF-8''Bu%27s%20%28final%29%2A.pdf",
        );
    });

    test("uses the fallback for an empty name", () => {
        expect(buildContentDisposition("inline", "", "dokumen")).toBe("inline; filename*=UTF-8''dokumen");
    });

    test("trims a long name without an extension", () => {
        const header = buildContentDisposition("inline", "x".repeat(255), "lampiran");
        expect(queryLength(header)).toBeLessThanOrEqual(512);
        expect(() => presign(header)).not.toThrow();
    });

    test("keeps the extension and the start of the base name after trimming", () => {
        const header = buildContentDisposition("inline", `${"z".repeat(600)}.xlsx`, "lampiran");
        expect(queryLength(header)).toBeLessThanOrEqual(512);
        expect(header).toEndWith(".xlsx");
        expect(header).toContain("filename*=UTF-8''zzz");
    });

    test("trims a suffix longer than 16 characters from its end, because it is part of the name", () => {
        const name = `Laporan.${"Bulanan Desember 2026 versi final ".repeat(10)}`;
        const header = buildContentDisposition("inline", name, "lampiran");
        expect(queryLength(header)).toBeLessThanOrEqual(512);
        expect(header).toStartWith(`${PREFIX("inline")}Laporan.Bulanan%20Desember`);
        expect(() => presign(header)).not.toThrow();
    });

    test("trims a long name that starts with its only dot from its end", () => {
        const header = buildContentDisposition("inline", `.${"x".repeat(600)}`, "lampiran");
        expect(queryLength(header)).toBeLessThanOrEqual(512);
        expect(header).toStartWith(`${PREFIX("inline")}.xxx`);
        expect(() => presign(header)).not.toThrow();
    });

    test("never splits a multi-byte character", () => {
        for (const name of [`${"清".repeat(300)}.pdf`, `${"😀".repeat(300)}.pdf`, `${"é".repeat(300)}.pdf`]) {
            const header = buildContentDisposition("inline", name, "lampiran");
            const encoded = header.slice(PREFIX("inline").length);
            expect(() => decodeURIComponent(encoded)).not.toThrow();
            const decoded = decodeURIComponent(encoded);
            expect(decoded).not.toContain("�");
            expect(Array.from(decoded).every((ch) => ch.codePointAt(0)! < 0xd800 || ch.codePointAt(0)! > 0xdfff)).toBe(true);
            expect(decoded).toEndWith(".pdf");
            expect(queryLength(header)).toBeLessThanOrEqual(512);
        }
    });
});
