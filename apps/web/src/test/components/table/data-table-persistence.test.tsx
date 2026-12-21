/** @vitest-environment jsdom */
import { fireEvent, render, screen } from "@testing-library/react";
import type { ColumnDef } from "@tanstack/react-table";
import { beforeEach, describe, expect, test } from "vitest";
import { DataTable } from "@/components/ui/table/data";

type Row = { code: string; name: string; qty: number };

const columns: ColumnDef<Row>[] = [
    { accessorKey: "code", header: "Kode" },
    { accessorKey: "name", header: "Nama" },
    { accessorKey: "qty", header: "Qty" },
];
const data: Row[] = [{ code: "FG001", name: "Parfum A", qty: 3 }];

const view = (tableId: string, cols: ColumnDef<Row>[] = columns) => (
    <DataTable tableId={tableId} columns={cols} data={data} page={1} pageSize={25} total={1}
        onPageChange={() => {}} onPageSizeChange={() => {}} />
);
const headers = () => screen.getAllByRole("columnheader").map((cell) => cell.dataset.columnId);
const stored = (key: string): unknown => JSON.parse(localStorage.getItem(key) ?? "null");

describe("DataTable preference persistence", () => {
    beforeEach(() => localStorage.clear());

    test("restores saved visibility, order and pins on mount", () => {
        localStorage.setItem("t-visibility", '{"qty":false}');
        localStorage.setItem("t-order", '["name","code","qty"]');
        localStorage.setItem("t-pinning", '{"left":["code"],"right":[]}');
        render(view("t"));
        expect(headers()).toEqual(["code", "name"]);
        expect(stored("t-visibility")).toEqual({ qty: false });
        expect(stored("t-pinning")).toEqual({ left: ["code"], right: [] });
    });

    test("columns that arrive after mount keep their saved order and pins", () => {
        localStorage.setItem("late-order", '["qty","name","code"]');
        localStorage.setItem("late-pinning", '{"left":["qty"],"right":[]}');
        const hook = render(view("late", columns.slice(0, 1)));
        hook.rerender(view("late"));
        expect(headers()).toEqual(["qty", "name", "code"]);
        expect(stored("late-order")).toEqual(["qty", "name", "code"]);
        expect(stored("late-pinning")).toEqual({ left: ["qty"], right: [] });
    });

    test("a user order change is saved and keeps saved ids of columns not rendered yet", async () => {
        localStorage.setItem("user-order", '["qty","later","name","code"]');
        render(view("user"));
        expect(headers()).toEqual(["qty", "name", "code"]);
        fireEvent.click(screen.getByRole("button", { name: "Kolom" }));
        fireEvent.click(await screen.findByRole("button", { name: "Reset ke Default" }));
        expect(stored("user-order")).toEqual(["qty", "name", "code", "later"]);
    });

    test("switching tableId loads that table's own visibility and order without overwriting it", () => {
        localStorage.setItem("one-visibility", '{"qty":false}');
        localStorage.setItem("two-visibility", '{"name":false}');
        localStorage.setItem("two-order", '["qty","code","name"]');
        const hook = render(view("one"));
        expect(headers()).toEqual(["code", "name"]);
        hook.rerender(view("two"));
        expect(headers()).toEqual(["qty", "code"]);
        expect(stored("one-visibility")).toEqual({ qty: false });
        expect(stored("two-visibility")).toEqual({ name: false });
        expect(stored("two-order")).toEqual(["qty", "code", "name"]);
    });
});
