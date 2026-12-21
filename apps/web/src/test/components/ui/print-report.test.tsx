/** @vitest-environment jsdom */
import { describe, expect, test, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { PrintReport } from "@/components/ui/print-report";
import { brand } from "@/lib/brand";

vi.mock("@/lib/brand", () => ({ brand: { name: "Brand <Uji> & Co" } }));

describe("PrintReport Component (Canonical Print Design)", () => {
    const mockColumns = [
        { key: "code", label: "KODE" },
        { key: "name", label: "NAMA" },
    ];
    const mockRows = [
        { code: "SUP-001", name: "PT Flamboyan Abadi" },
        { code: "SUP-002", name: "CV Aroma Jaya" },
    ];

    test("renders header, auto-generated stamp, and table with canonical classes", () => {
        const { container } = render(
            <PrintReport
                title="Daftar Supplier"
                subtitle="Laporan Master Data"
                columns={mockColumns}
                rows={mockRows}
            />
        );

        expect(container.querySelector(".print-only")).not.toBeNull();
        expect(screen.getByText(`Daftar Supplier - ${brand.name}`)).not.toBeNull();
        expect(screen.getByText("Laporan Master Data")).not.toBeNull();
        expect(screen.getByText(`${brand.name} - AUTO GENERATED`)).not.toBeNull();
        expect(screen.getByText("PT Flamboyan Abadi")).not.toBeNull();
        expect(screen.getByText("Dibuat Oleh:")).not.toBeNull();
        expect(screen.getByText("( PPIC )")).not.toBeNull();
        expect(screen.getByText("Disetujui Oleh:")).not.toBeNull();
        expect(screen.getByText("( Direktur / CSCO )")).not.toBeNull();
    });
});
