/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import type { ColumnDef } from "@tanstack/react-table";
import { beforeEach, describe, expect, test } from "vitest";
import { DataTable } from "@/components/ui/table/data";

type Row = { code: string; net_stock: number; in_qc: number };

const columns: ColumnDef<Row>[] = [
    { accessorKey: "code", header: "Kode" },
    { id: "net_stock", accessorKey: "net_stock", header: () => <span>Net Stock</span>, meta: { label: "Net Stock" } },
    { id: "in_qc", accessorKey: "in_qc", header: () => <span>In QC</span> },
];
const data: Row[] = [{ code: "RM001", net_stock: 3, in_qc: 1 }];

const renderTable = () => render(
    <DataTable tableId="column-settings" columns={columns} data={data} page={1} pageSize={25} total={1}
        onPageChange={() => {}} onPageSizeChange={() => {}} />,
);

const openSettings = async () => {
    renderTable();
    fireEvent.click(screen.getByRole("button", { name: "Kolom" }));
    await screen.findByRole("button", { name: "Reset ke Default" });
};

describe("ColumnSettings labels", () => {
    beforeEach(() => localStorage.clear());

    test("the trigger keeps the name Kolom and wraps its text in a label span", () => {
        renderTable();
        const trigger = screen.getByRole("button", { name: "Kolom" });
        expect(trigger.querySelector('[data-slot="column-settings-label"]')?.textContent).toBe("Kolom");
    });

    test("a renderer header shows its meta.label, not the column id", async () => {
        await openSettings();
        expect(screen.getByRole("checkbox", { name: "Net Stock" })).toBeTruthy();
        expect(screen.queryByRole("checkbox", { name: "net_stock" })).toBeNull();
    });

    test("a string header stays the label", async () => {
        await openSettings();
        expect(screen.getByRole("checkbox", { name: "Kode" })).toBeTruthy();
    });

    test("a renderer header without meta.label falls back to the column id", async () => {
        await openSettings();
        expect(screen.getByRole("checkbox", { name: "in_qc" })).toBeTruthy();
    });
});
