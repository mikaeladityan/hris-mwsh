/** @vitest-environment jsdom */
import { render, screen } from "@testing-library/react";
import { getCoreRowModel, useReactTable, type ColumnDef, type ColumnOrderState } from "@tanstack/react-table";
import { expect, test } from "vitest";
import { DataTableGrid } from "@/components/ui/table/data-table-grid";

type Row = { a: string };
const columns: ColumnDef<Row>[] = [
    { id: "a", header: "A", cell: () => "1" },
    { id: "b", header: "B", cell: () => "2" },
    { id: "c", header: "C", cell: () => "3" },
];

function Grid({ order }: { order: ColumnOrderState }) {
    const table = useReactTable({ data: [{ a: "x" }], columns, getCoreRowModel: getCoreRowModel(), state: { columnOrder: order } });
    return <DataTableGrid table={table} columnOrder={order} enableReorder setColumnOrder={() => {}} />;
}

test("a column order swap keeps the same header DOM nodes, so a running drag keeps its element", () => {
    const view = render(<Grid order={["a", "b", "c"]} />);
    const before = screen.getByRole("columnheader", { name: "A" });
    view.rerender(<Grid order={["b", "a", "c"]} />);
    expect(screen.getAllByRole("columnheader").map((cell) => cell.textContent)).toEqual(["B", "A", "C"]);
    expect(screen.getByRole("columnheader", { name: "A" })).toBe(before);
});
