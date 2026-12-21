import { describe, expect, test, vi } from "vitest";
import { renderCanonicalPrintHtml, renderDocumentPrintHtml } from "@/lib/utils/print-report";

vi.mock("@/lib/brand", () => ({ brand: { name: "Brand <Uji> & Co" } }));
const escapedBrand = "Brand &lt;Uji&gt; &amp; Co";

describe("renderCanonicalPrintHtml (Print Report Standard Canonical)", () => {
    const mockColumns = [
        { key: "code", label: "KODE" },
        { key: "name", label: "NAMA" },
        { key: "stock", label: "STOK" },
    ];

    const mockRows = [
        { code: "RM-001", name: "Fragrance Rose", stock: 150 },
        { code: "RM-002", name: "Alcohol 96%", stock: 500 },
    ];

    test("generates full HTML with 2-column header, auto-generated stamp, and border-b-2", () => {
        const html = renderCanonicalPrintHtml({
            title: "Daftar Raw Material",
            subtitle: "Laporan Master / Inventory Data",
            columns: mockColumns,
            rows: mockRows,
        });

        expect(html).toContain("<!doctype html>");
        expect(html).toContain(`Daftar Raw Material - ${escapedBrand}`);
        expect(html).toContain("Laporan Master / Inventory Data");
        expect(html).toContain(`${escapedBrand} - AUTO GENERATED`);
        expect(html).toContain("Tanggal Cetak:");
        expect(html).toContain("border-b-2 border-slate-900");
    });

    test("generates table structure with # column, header cell styles, and zebra stripe classes", () => {
        const html = renderCanonicalPrintHtml({
            title: "Test Table",
            columns: mockColumns,
            rows: mockRows,
        });

        expect(html).toContain('<th style="width:40px">#</th>');
        expect(html).toContain("<th>KODE</th>");
        expect(html).toContain("<th>NAMA</th>");
        expect(html).toContain("<th>STOK</th>");
        expect(html).toContain("RM-001");
        expect(html).toContain("Fragrance Rose");
        expect(html).toContain("150");
        expect(html).toContain("tbody tr:nth-child(even)");
    });

    test("includes 3-column signature area with PPIC, Head Dept/Manager, and Direktur/CSCO", () => {
        const html = renderCanonicalPrintHtml({
            title: "Test Signatures",
            columns: mockColumns,
            rows: mockRows,
        });

        expect(html).toContain("Dibuat Oleh:");
        expect(html).toContain("( PPIC )");
        expect(html).toContain("Diketahui Oleh:");
        expect(html).toContain("( Head Dept / Manager )");
        expect(html).toContain("Disetujui Oleh:");
        expect(html).toContain("( Direktur / CSCO )");
        expect(html).toContain("break-inside: avoid");
    });

    test("includes canonical @media print CSS rules for A4 landscape and table headers", () => {
        const html = renderCanonicalPrintHtml({
            title: "Test CSS",
            columns: mockColumns,
            rows: mockRows,
        });

        expect(html).toContain("size: A4 landscape;");
        expect(html).toContain("margin: 10mm 5mm;");
        expect(html).toContain("thead { display: table-header-group; }");
        expect(html).toContain("padding-top: 30px !important;");
        expect(html).toContain("break-inside: avoid !important;");
        expect(html).toContain("-webkit-print-color-adjust: exact;");
    });

    test("escapes HTML in data cells and titles to prevent XSS", () => {
        const html = renderCanonicalPrintHtml({
            title: '<script>alert("xss")</script>',
            columns: [{ key: "name", label: "NAMA" }],
            rows: [{ name: '<b>Bad & "Ugly"</b>' }],
        });

        expect(html).not.toContain('<script>alert("xss")</script>');
        expect(html).toContain("&lt;script&gt;alert(&quot;xss&quot;)&lt;/script&gt;");
        expect(html).toContain("&lt;b&gt;Bad &amp; &quot;Ugly&quot;&lt;/b&gt;");
    });
});

describe("renderDocumentPrintHtml (document print: metadata, items, watermark, signatures)", () => {
    const base = {
        title: "Dokumen QC",
        documentNumber: "QCH-2026-0001",
        revision: 2,
        status: "Menunggu Kepala QC",
        fields: [
            { label: "Supplier", value: "PT Pemasok" },
            { label: "Catatan", value: null },
        ],
        columns: [
            { key: "rm", label: "Material" },
            { key: "qty", label: "Jumlah", align: "right" as const },
        ],
        rows: [{ rm: "Alkohol", qty: 80 }],
        signatures: [
            { title: "Dibuat oleh", role: "Petugas QC", name: "Ani", detail: "ani@example.com" },
            { title: "Disetujui", role: "Kepala QC", name: null, detail: null },
            { title: "Disetujui", role: "Kepala Gudang RM", name: null, detail: null },
            { title: "Diserahkan oleh", role: "Petugas penyerah", name: null, detail: null },
            { title: "Diterima oleh", role: "Petugas gudang RM", name: null, detail: null },
        ],
        generatedAt: new Date("2026-10-19T03:00:00.000Z"),
    };

    test("prints the number, revision, status, metadata, and item rows", () => {
        const html = renderDocumentPrintHtml(base);
        expect(html).toContain("QCH-2026-0001");
        expect(html).toContain("Revisi 2");
        expect(html).toContain("Menunggu Kepala QC");
        expect(html).toContain("PT Pemasok");
        expect(html).toContain("<th>Material</th>");
        expect(html).toContain('<td class="num">80</td>');
        // A blank metadata value prints a dash, not "null".
        expect(html).not.toContain(">null<");
    });

    test("lays out five signatures in a three-column grid and keeps the identity block on one page", () => {
        const html = renderDocumentPrintHtml(base);
        expect(html.match(/class="sig-box"/g)).toHaveLength(5);
        expect(html).toContain("grid-template-columns: repeat(3, 1fr)");
        expect(html).toContain('class="doc-meta"');
        expect(html).toMatch(/\.doc-meta \{[^}]*break-inside: avoid/);
        expect(html).toContain("thead { display: table-header-group; }");
        expect(html).toContain("size: A4 landscape;");
        expect(html).toContain("Ani");
        expect(html).toContain("ani@example.com");
    });

    test("prints the watermark only when one is given", () => {
        expect(renderDocumentPrintHtml(base)).not.toContain('class="watermark"');
        const marked = renderDocumentPrintHtml({ ...base, watermark: "BELUM DISETUJUI" });
        expect(marked).toContain('<div class="watermark" aria-hidden="true">BELUM DISETUJUI</div>');
    });

    test("escapes every free-text value, including fields, rows, signatures, and the watermark", () => {
        const evil = '<img src=x onerror="alert(1)">';
        const html = renderDocumentPrintHtml({
            ...base,
            title: evil,
            documentNumber: evil,
            status: evil,
            watermark: evil,
            fields: [{ label: evil, value: evil }],
            rows: [{ rm: evil, qty: 1 }],
            signatures: [{ title: evil, role: evil, name: evil, detail: evil }],
            footnote: evil,
        });
        expect(html).not.toContain("<img");
        expect(html).toContain("&lt;img src=x onerror=&quot;alert(1)&quot;&gt;");
    });

    test("does not change the canonical list print", () => {
        const before = renderCanonicalPrintHtml({ title: "Daftar", columns: [{ key: "a", label: "A" }], rows: [{ a: 1 }] });
        expect(before).toContain("( Direktur / CSCO )");
        expect(before).not.toContain('class="doc-meta"');
    });
});
