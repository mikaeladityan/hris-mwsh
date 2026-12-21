import { brand } from "@/lib/brand";
export interface PrintReportColumn {
    key: string;
    label: string;
}

export interface PrintReportOptions {
    title: string;
    subtitle?: string;
    columns: PrintReportColumn[];
    rows: Record<string, unknown>[];
    preparedBy?: PrintReportIdentity;
}

export interface PrintReportIdentity {
    fullName: string;
    position: string;
    division: string;
}

function escapeHtml(s: string | number | null | undefined): string {
    if (s == null) return "";
    return String(s)
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;");
}

/**
 * Helper kanonikal untuk menghasilkan HTML laporan siap cetak (A4 Landscape)
 * dengan struktur Header 2 kolom, tabel bergaris tegas, dan 3 kolom blok tanda tangan.
 * Sesuai panduan SOP @.claude/skills/frontend-ui-design (Bagian 10: Print Layout Standards).
 */
export function renderCanonicalPrintHtml({
    title,
    subtitle = "Laporan Master / Inventory Data",
    columns,
    rows,
    preparedBy,
}: PrintReportOptions): string {
    const now = new Date().toLocaleString("id-ID", {
        dateStyle: "long",
        timeStyle: "short",
    });

    const thead = columns
        .map((c) => `<th>${escapeHtml(c.label)}</th>`)
        .join("");

    const tbody = rows
        .map((row, i) => {
            const cells = columns
                .map((c) => {
                    const value = row[c.key];
                    const isNum = typeof value === "number";
                    return `<td class="${isNum ? "num" : ""}">${escapeHtml(value != null ? value as string | number : "—")}</td>`;
                })
                .join("");
            return `<tr><td class="num">${i + 1}</td>${cells}</tr>`;
        })
        .join("");

    return `<!doctype html>
<html lang="id">
<head>
    <meta charset="utf-8" />
    <title>${escapeHtml(title)} - ${escapeHtml(brand.name)}</title>
    <style>
        * { box-sizing: border-box; }
        html, body {
            margin: 0;
            padding: 0;
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            color: #0f172a;
            background: #fff;
        }
        body { padding: 24px; font-size: 11px; }
        
        .header {
            display: flex;
            justify-content: space-between;
            align-items: flex-start;
            margin-bottom: 24px;
            padding-bottom: 16px;
            border-bottom: 2px solid #0f172a;
        }
        .header-left h1 {
            margin: 0 0 4px;
            font-size: 20px;
            font-weight: 700;
            text-transform: uppercase;
            letter-spacing: -0.025em;
        }
        .header-left p.subtitle {
            margin: 0;
            font-size: 10px;
            color: #64748b;
            font-weight: 500;
        }
        .header-right {
            text-align: right;
        }
        .header-right p.print-date {
            margin: 0 0 2px;
            font-size: 11px;
            font-weight: 700;
        }
        .header-right p.stamp {
            margin: 0;
            font-size: 10px;
            color: #64748b;
            text-transform: uppercase;
            font-weight: 700;
            letter-spacing: -0.05em;
        }

        table {
            width: 100%;
            border-collapse: collapse;
            font-size: 11px;
            border: 1px solid #cbd5e1;
        }
        thead th {
            background: #f1f5f9;
            color: #0f172a;
            text-align: left;
            font-weight: 900;
            font-size: 9px;
            letter-spacing: 0.05em;
            text-transform: uppercase;
            padding: 6px 8px;
            border: 1px solid #cbd5e1;
        }
        tbody td {
            padding: 5px 8px;
            border: 1px solid #cbd5e1;
            vertical-align: top;
        }
        tbody tr:nth-child(even) td { background: #f8fafc; }
        td.num { text-align: right; font-variant-numeric: tabular-nums; }

        .signature-area {
            margin-top: 32px;
            width: 100%;
            display: flex;
            justify-content: space-between;
            align-items: flex-start;
            break-inside: avoid;
            page-break-inside: avoid;
        }
        .sig-box {
            text-align: center;
            width: 200px;
        }
        .sig-title {
            font-weight: 700;
            font-size: 10px;
            margin: 0 0 56px 0;
            text-transform: uppercase;
            letter-spacing: 0.1em;
            color: #1e293b;
            text-decoration: underline;
            text-underline-offset: 4px;
        }
        .sig-line {
            border-top: 1px solid #0f172a;
            margin: 0 auto 4px auto;
            width: 180px;
        }
        .sig-role {
            margin: 0;
            font-size: 9px;
            color: #64748b;
            font-weight: 700;
            text-transform: uppercase;
            font-style: italic;
        }

        .toolbar {
            display: flex;
            gap: 8px;
            margin-bottom: 16px;
        }
        .toolbar button {
            font-family: inherit;
            font-size: 12px;
            font-weight: 600;
            padding: 6px 14px;
            border: 1px solid #cbd5e1;
            background: #fff;
            border-radius: 4px;
            cursor: pointer;
        }
        .toolbar button.primary {
            background: #0f172a;
            color: #fff;
            border-color: #0f172a;
        }

        @media print {
            @page {
                size: A4 landscape;
                margin: 10mm 5mm;
            }
            body { padding: 0; font-size: 10px; }
            .toolbar { display: none !important; }
            thead { display: table-header-group; }
            thead tr:first-child th { padding-top: 30px !important; }
            tr {
                break-inside: avoid !important;
                page-break-inside: avoid !important;
            }
            table, th, td {
                -webkit-print-color-adjust: exact;
                print-color-adjust: exact;
                border-collapse: collapse;
            }
        }
    </style>
</head>
<body>
    <div class="toolbar">
        <button class="primary" onclick="window.print()">Cetak / Simpan PDF</button>
        <button onclick="window.close()">Tutup</button>
    </div>

    <div class="header flex justify-between items-start mb-6 border-b-2 border-slate-900 pb-4">
        <div class="header-left">
            <h1 class="text-xl font-bold uppercase tracking-tight">${escapeHtml(title)} - ${escapeHtml(brand.name)}</h1>
            <p class="subtitle text-[10px] text-slate-500 font-medium">${escapeHtml(subtitle)}</p>
        </div>
        <div class="header-right text-right">
            <p class="print-date font-bold">Tanggal Cetak: ${escapeHtml(now)}</p>
            <p class="stamp text-[10px] text-slate-500 uppercase font-bold tracking-tighter">${escapeHtml(brand.name)} - AUTO GENERATED</p>
        </div>
    </div>

    <table>
        <thead>
            <tr><th style="width:40px">#</th>${thead}</tr>
        </thead>
        <tbody>${tbody}
        </tbody>
    </table>

    <div class="signature-area" style="break-inside: avoid; page-break-inside: avoid;">
        <div class="sig-box">
            <p class="sig-title underline">Dibuat Oleh:</p>
            <div class="sig-line"></div>
            <p class="sig-role">${escapeHtml(preparedBy?.fullName ?? "( PPIC )")}</p>
            <p class="sig-role">${escapeHtml(preparedBy ? `${preparedBy.position} — ${preparedBy.division}` : "")}</p>
        </div>
        <div class="sig-box">
            <p class="sig-title underline">Diketahui Oleh:</p>
            <div class="sig-line"></div>
            <p class="sig-role">( Head Dept / Manager )</p>
        </div>
        <div class="sig-box">
            <p class="sig-title underline">Disetujui Oleh:</p>
            <div class="sig-line"></div>
            <p class="sig-role">( Direktur / CSCO )</p>
        </div>
    </div>

    <script>
        window.addEventListener("load", () => {
            setTimeout(() => window.print(), 200);
        });
    </script>
</body>
</html>`;
}

// ─── Document print (metadata, items, watermark, signatures) ─────────────────
// For one business document, not a list. renderCanonicalPrintHtml above stays unchanged for list callers.

export interface PrintDocumentField {
    label: string;
    value: string | number | null | undefined;
}

export interface PrintDocumentColumn {
    key: string;
    label: string;
    align?: "left" | "right";
}

export interface PrintDocumentSignature {
    /** Heading above the signature space, for example "Disetujui". */
    title: string;
    /** Position below the line, for example "Kepala QC". */
    role: string;
    /** Printed name from server data; null leaves the name line empty. */
    name: string | null;
    /** Server identity and time, for example "email · 18 Okt 2026 14.30 WIB". */
    detail: string | null;
}

export interface PrintDocumentOptions {
    title: string;
    documentNumber: string;
    revision?: number;
    status: string;
    /** Identity block: kept on one page. */
    fields: PrintDocumentField[];
    columns: PrintDocumentColumn[];
    rows: Array<Record<string, string | number | null | undefined>>;
    /** Large diagonal status mark, for example "BELUM DISETUJUI". */
    watermark?: string | null;
    /** Signature boxes in print order, three per row. */
    signatures: PrintDocumentSignature[];
    footnote?: string;
    generatedAt?: Date;
}

/**
 * HTML for one A4 landscape, grayscale document: header with number, revision and status, an
 * identity block that does not split over pages, an item table with repeating headers, an optional
 * watermark, and a signature grid (three per row). Every free-text value is escaped.
 */
export function renderDocumentPrintHtml({
    title,
    documentNumber,
    revision,
    status,
    fields,
    columns,
    rows,
    watermark,
    signatures,
    footnote,
    generatedAt = new Date(),
}: PrintDocumentOptions): string {
    const printedAt = generatedAt.toLocaleString("id-ID", { dateStyle: "long", timeStyle: "short", timeZone: "Asia/Jakarta" });
    const cellClass = (column: PrintDocumentColumn) => (column.align === "right" ? ' class="num"' : "");
    const meta = fields
        .map((field) => `<div class="meta-row"><span class="meta-label">${escapeHtml(field.label)}</span><span class="meta-value">${escapeHtml(field.value ?? "—")}</span></div>`)
        .join("");
    const thead = columns.map((column) => `<th${cellClass(column)}>${escapeHtml(column.label)}</th>`).join("");
    const tbody = rows
        .map((row) => `<tr>${columns.map((column) => `<td${cellClass(column)}>${escapeHtml(row[column.key] ?? "—")}</td>`).join("")}</tr>`)
        .join("");
    const signatureBoxes = signatures
        .map((signature) => `<div class="sig-box">
            <p class="sig-title">${escapeHtml(signature.title)}</p>
            <div class="sig-space"></div>
            <p class="sig-name">${escapeHtml(signature.name ?? "")}</p>
            <div class="sig-line"></div>
            <p class="sig-role">${escapeHtml(signature.role)}</p>
            <p class="sig-detail">${escapeHtml(signature.detail ?? "")}</p>
        </div>`)
        .join("");
    const revisionText = revision === undefined ? "" : ` · Revisi ${escapeHtml(revision)}`;

    return `<!doctype html>
<html lang="id">
<head>
    <meta charset="utf-8" />
    <title>${escapeHtml(documentNumber)} - ${escapeHtml(title)}</title>
    <style>
        * { box-sizing: border-box; }
        html, body { margin: 0; padding: 0; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; color: #0f172a; background: #fff; }
        body { padding: 24px; font-size: 11px; }
        .header { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; padding-bottom: 12px; margin-bottom: 12px; border-bottom: 2px solid #0f172a; }
        .header h1 { margin: 0 0 4px; font-size: 18px; font-weight: 700; text-transform: uppercase; }
        .header .doc-number { margin: 0; font-size: 13px; font-weight: 700; font-variant-numeric: tabular-nums; }
        .header .doc-status { margin: 4px 0 0; font-size: 11px; font-weight: 700; text-transform: uppercase; }
        .header .print-date { margin: 0; font-size: 10px; color: #475569; text-align: right; }
        .doc-meta { display: grid; grid-template-columns: repeat(2, 1fr); gap: 4px 24px; margin-bottom: 12px; padding: 8px; border: 1px solid #94a3b8; break-inside: avoid; page-break-inside: avoid; }
        .meta-row { display: flex; gap: 8px; }
        .meta-label { min-width: 140px; color: #475569; font-weight: 700; text-transform: uppercase; font-size: 9px; }
        .meta-value { font-weight: 600; }
        table { width: 100%; border-collapse: collapse; border: 1px solid #64748b; }
        thead th { background: #e2e8f0; text-align: left; font-weight: 900; font-size: 9px; text-transform: uppercase; padding: 6px 8px; border: 1px solid #64748b; }
        tbody td { padding: 5px 8px; border: 1px solid #94a3b8; vertical-align: top; }
        tbody tr:nth-child(even) td { background: #f8fafc; }
        .num { text-align: right; font-variant-numeric: tabular-nums; }
        .signature-area { margin-top: 24px; display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px 24px; break-inside: avoid; page-break-inside: avoid; }
        .sig-box { text-align: center; }
        .sig-title { margin: 0; font-weight: 700; font-size: 10px; text-transform: uppercase; }
        .sig-space { height: 48px; }
        .sig-name { margin: 0; min-height: 14px; font-weight: 700; }
        .sig-line { border-top: 1px solid #0f172a; margin: 2px auto 4px; width: 80%; }
        .sig-role { margin: 0; font-size: 9px; font-weight: 700; text-transform: uppercase; color: #334155; }
        .sig-detail { margin: 2px 0 0; min-height: 12px; font-size: 9px; color: #475569; }
        .footnote { margin-top: 16px; font-size: 9px; color: #475569; }
        .watermark { position: fixed; top: 45%; left: 50%; transform: translate(-50%, -50%) rotate(-24deg); font-size: 72px; font-weight: 900; color: #0f172a; opacity: 0.08; white-space: nowrap; pointer-events: none; z-index: 0; }
        .toolbar { display: flex; gap: 8px; margin-bottom: 16px; }
        .toolbar button { font-family: inherit; font-size: 12px; font-weight: 600; padding: 6px 14px; border: 1px solid #cbd5e1; background: #fff; border-radius: 4px; cursor: pointer; }
        .toolbar button.primary { background: #0f172a; color: #fff; border-color: #0f172a; }
        @media print {
            @page { size: A4 landscape; margin: 10mm 8mm; }
            body { padding: 0; font-size: 10px; }
            .toolbar { display: none !important; }
            thead { display: table-header-group; }
            tr { break-inside: avoid !important; page-break-inside: avoid !important; }
            table, th, td, .watermark { -webkit-print-color-adjust: exact; print-color-adjust: exact; }
        }
    </style>
</head>
<body>
    <div class="toolbar">
        <button class="primary" onclick="window.print()">Cetak / Simpan PDF</button>
        <button onclick="window.close()">Tutup</button>
    </div>
    ${watermark ? `<div class="watermark" aria-hidden="true">${escapeHtml(watermark)}</div>` : ""}
    <div class="header">
        <div>
            <h1>${escapeHtml(title)}</h1>
            <p class="doc-number">${escapeHtml(documentNumber)}${revisionText}</p>
            <p class="doc-status">Status: ${escapeHtml(status)}</p>
        </div>
        <p class="print-date">Tanggal cetak: ${escapeHtml(printedAt)} WIB</p>
    </div>
    <div class="doc-meta">${meta}</div>
    <table>
        <thead><tr>${thead}</tr></thead>
        <tbody>${tbody}</tbody>
    </table>
    <div class="signature-area">${signatureBoxes}</div>
    ${footnote ? `<p class="footnote">${escapeHtml(footnote)}</p>` : ""}
    <script>
        window.addEventListener("load", () => {
            setTimeout(() => window.print(), 200);
        });
    </script>
</body>
</html>`;
}
