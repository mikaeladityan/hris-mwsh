/** @vitest-environment jsdom */
import { render, screen } from "@testing-library/react";
import type { ColumnDef } from "@tanstack/react-table";
import { expect, test } from "vitest";
import { DataTable } from "@/components/ui/table/data";

type Row = { code: string; qty: number };

const columns: ColumnDef<Row>[] = [
    { accessorKey: "code", header: "Kode" },
    { accessorKey: "qty", header: "Qty" },
];
const data: Row[] = [
    { code: "FG001", qty: 3 },
    { code: "FG002", qty: 5 },
];

test("BR11 guard: the table box creates its own stacking context", () => {
    render(
        <DataTable tableId="stacking" columns={columns} data={data} page={1} pageSize={25} total={2}
            onPageChange={() => {}} onPageSizeChange={() => {}} />
    );
    const box = screen.getByRole("table").closest(".overflow-hidden");
    expect(box).not.toBeNull();
    expect(box?.className.split(" ")).toContain("isolate");
});
