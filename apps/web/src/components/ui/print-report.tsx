import type { PrintReportColumn } from "@/lib/utils/print-report";
import { brand } from "@/lib/brand";

export interface PrintReportProps {
    title: string;
    subtitle?: string;
    columns: PrintReportColumn[];
    rows: Record<string, unknown>[];
}

/**
 * Komponen cetak laporan siap pakai (React component) dengan spesifikasi canonical
 * @.claude/skills/frontend-ui-design (Bagian 10: Print Layout Standards).
 * Disembunyikan di layar normal (`hidden`), aktif di mode cetak (`print:block`).
 */
export function PrintReport({
    title,
    subtitle = "Laporan Master / Inventory Data",
    columns,
    rows,
}: PrintReportProps) {
    const now = new Date().toLocaleString("id-ID", {
        dateStyle: "long",
        timeStyle: "short",
    });

    return (
        <div className="print-only hidden print:block p-4 bg-white min-h-screen font-sans text-[10px] text-slate-900">
            {/* Header 2 kolom dengan border bawah */}
            <div className="flex justify-between items-start mb-6 border-b-2 border-slate-900 pb-4">
                <div>
                    <h1 className="text-xl font-bold uppercase tracking-tight">
                        {title} - {brand.name}
                    </h1>
                    <p className="text-[10px] text-slate-500 font-medium">{subtitle}</p>
                </div>
                <div className="text-right">
                    <p className="font-bold">Tanggal Cetak: {now}</p>
                    <p className="text-[10px] text-slate-500 uppercase font-bold tracking-tighter">
                        {brand.name} - AUTO GENERATED
                    </p>
                </div>
            </div>

            {/* Tabel data siap A4 Landscape */}
            <table className="w-full border-collapse border border-slate-300">
                <thead>
                    <tr className="bg-slate-50">
                        <th className="border border-slate-300 px-1 py-1 text-[9px] font-black uppercase text-left w-10">
                            #
                        </th>
                        {columns.map((c) => (
                            <th
                                key={c.key}
                                className="border border-slate-300 px-1 py-1 text-[9px] font-black uppercase text-left"
                            >
                                {c.label}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {rows.map((row, idx) => (
                        <tr
                            key={idx}
                            className={idx % 2 === 1 ? "bg-slate-50/50" : ""}
                            style={{ breakInside: "avoid", pageBreakInside: "avoid" }}
                        >
                            <td className="border border-slate-300 px-1 py-1 text-right tabular-nums font-medium">
                                {idx + 1}
                            </td>
                            {columns.map((c) => {
                                const val = row[c.key];
                                const isNum = typeof val === "number";
                                return (
                                    <td
                                        key={c.key}
                                        className={`border border-slate-300 px-1 py-1 ${
                                            isNum ? "text-right tabular-nums" : "text-left"
                                        }`}
                                    >
                                        {val != null ? String(val) : "—"}
                                    </td>
                                );
                            })}
                        </tr>
                    ))}
                </tbody>
            </table>

            {/* Blok tanda tangan 3 kolom */}
            <div
                className="mt-6 w-full"
                style={{ breakInside: "avoid", pageBreakInside: "avoid" }}
            >
                <div className="flex justify-between items-start">
                    <div className="text-center w-64">
                        <p className="font-bold text-[10px] mb-14 uppercase tracking-widest text-slate-800 underline underline-offset-4">
                            Dibuat Oleh:
                        </p>
                        <div className="border-t border-slate-900 mx-auto w-48 mb-1" />
                        <p className="text-[9px] text-slate-500 font-bold uppercase italic">
                            ( PPIC )
                        </p>
                    </div>
                    <div className="text-center w-64">
                        <p className="font-bold text-[10px] mb-14 uppercase tracking-widest text-slate-800 underline underline-offset-4">
                            Diketahui Oleh:
                        </p>
                        <div className="border-t border-slate-900 mx-auto w-48 mb-1" />
                        <p className="text-[9px] text-slate-500 font-bold uppercase italic">
                            ( Head Dept / Manager )
                        </p>
                    </div>
                    <div className="text-center w-64">
                        <p className="font-bold text-[10px] mb-14 uppercase tracking-widest text-slate-800 underline underline-offset-4">
                            Disetujui Oleh:
                        </p>
                        <div className="border-t border-slate-900 mx-auto w-48 mb-1" />
                        <p className="text-[9px] text-slate-500 font-bold uppercase italic">
                            ( Direktur / CSCO )
                        </p>
                    </div>
                </div>
            </div>
        </div>
    );
}
