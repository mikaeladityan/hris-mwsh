/** @vitest-environment jsdom */
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ColumnDef } from "@tanstack/react-table";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { DataTable } from "@/components/ui/table/data";

type Row = { code: string; name: string };

const columns: ColumnDef<Row>[] = [
    { accessorKey: "code", header: "Kode", cell: ({ row }) => row.original.code },
    { accessorKey: "name", header: "Nama", cell: ({ row }) => row.original.name },
];

describe("DataTable grid borders", () => {
    beforeEach(() => window.localStorage.clear());

    test("spans grouped headers and footers while retaining sticky NIK cells", () => {
        const grouped: ColumnDef<Row>[] = [
            { accessorKey: "code", header: "NIK", footer: "Total halaman", enablePinning: false },
            { id: "branch-a", header: "Cabang A", enablePinning: false, columns: [
                { accessorKey: "name", header: "2026-04-01", footer: "3", enablePinning: false },
                { id: "day-two", header: "2026-04-02", cell: () => "0", footer: "0", enablePinning: false },
            ] },
        ];
        render(<DataTable tableId="grouped-view" columns={grouped} data={[{ code: "EMP001", name: "3" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}}
            enableReorder={false} persistState={false} showFooter stickyFirstColumn />);
        expect(screen.getByRole("columnheader", { name: /^Cabang A$/ }).getAttribute("colspan")).toBe("2");
        // The ungrouped NIK header spans both header rows; the leaf row holds only the grouped leaves.
        const codeHeader = screen.getByRole("columnheader", { name: /^NIK$/ });
        expect(codeHeader.getAttribute("rowspan")).toBe("2");
        expect(codeHeader.className).toContain("left-0");
        const table = screen.getByRole("table");
        const headerRows = [...table.querySelectorAll("thead tr")];
        expect(headerRows).toHaveLength(2);
        expect([...headerRows[0]!.children].reduce((sum, cell) => sum + Number(cell.getAttribute("colspan") ?? 1), 0)).toBe(3);
        expect([...headerRows[1]!.children].map((cell) => cell.textContent)).toEqual(["2026-04-01", "2026-04-02"]);
        expect(headerRows[1]!.children[0]?.className).not.toContain("left-0");
        for (const row of table.querySelectorAll("tfoot tr")) {
            expect([...row.children].reduce((sum, cell) => sum + Number(cell.getAttribute("colspan") ?? 1), 0)).toBe(3);
            expect(row.children[0]?.className).toContain("left-0");
        }
        expect(screen.getByRole("cell", { name: "EMP001" }).className).toContain("left-0");
        expect(table.querySelector("tfoot")?.textContent).toContain("Total halaman");
    });

    test("keeps the footer row and the scroll box inside a short viewport", () => {
        const withFooter: ColumnDef<Row>[] = [
            { accessorKey: "code", header: "Kode", footer: "Total halaman" },
            { accessorKey: "name", header: "Nama", footer: "3" },
        ];
        render(<DataTable tableId="footer-view" columns={withFooter} data={[{ code: "EMP001", name: "3" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}}
            enableReorder={false} persistState={false} showFooter />);
        const tfoot = screen.getByRole("table").querySelector("tfoot");
        // The footer stays visible at the bottom of the scroll box on a landscape or short screen.
        expect(tfoot?.className).toContain("sticky");
        expect(tfoot?.className).toContain("bottom-0");
        // The scroll box follows the dynamic viewport height instead of a fixed 600px cap.
        const scrollBox = tfoot?.closest(".overflow-auto");
        expect(scrollBox?.className).toContain("100dvh");
        expect(scrollBox?.className).not.toMatch(/(^|\s)max-h-\[600px\](\s|$)/);
    });

    test("a pinned group header takes its side and offset anchor from the leaves of its own segment", async () => {
        type Wide = { code: string };
        const grouped: ColumnDef<Wide>[] = [
            { id: "code", header: "Kode", cell: () => "x" },
            { id: "period", header: "Periode Kerja", columns: [
                { id: "qty", header: "Qty", cell: () => "1" },
                { id: "fix", header: "Fix", cell: () => "2" },
                { id: "state", header: "State", cell: () => "3" },
            ] },
        ];
        const renderGrouped = (tableId: string) => render(<DataTable tableId={tableId} columns={grouped} data={[{ code: "A" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} />);

        window.localStorage.setItem("period-all-pinning", JSON.stringify({ left: ["code", "qty", "fix", "state"], right: [] }));
        const all = renderGrouped("period-all");
        await waitFor(() => expect(screen.getByRole("columnheader", { name: "Periode Kerja" }).getAttribute("data-pin-side")).toBe("left"));
        expect(screen.getByRole("columnheader", { name: "Periode Kerja" }).getAttribute("data-pin-anchor")).toBe("qty");
        // Every column pinned leaves the center empty; both header rows and all headers stay.
        expect(screen.getByRole("table").querySelectorAll("thead tr")).toHaveLength(2);
        expect(screen.getByRole("columnheader", { name: "Kode" }).getAttribute("rowspan")).toBe("2");
        all.unmount();

        window.localStorage.setItem("period-right-pinning", JSON.stringify({ left: [], right: ["qty", "fix", "state"] }));
        const right = renderGrouped("period-right");
        await waitFor(() => expect(screen.getByRole("columnheader", { name: "Periode Kerja" }).getAttribute("data-pin-side")).toBe("right"));
        expect(screen.getByRole("columnheader", { name: "Periode Kerja" }).getAttribute("data-pin-anchor")).toBe("state");
        right.unmount();

        // One pinned leaf splits the group: only its own segment is sticky.
        window.localStorage.setItem("period-one-pinning", JSON.stringify({ left: ["fix"], right: [] }));
        renderGrouped("period-one");
        await waitFor(() => expect(screen.getAllByRole("columnheader", { name: "Periode Kerja" })).toHaveLength(2));
        const [pinnedSegment, centerSegment] = screen.getAllByRole("columnheader", { name: "Periode Kerja" });
        expect(pinnedSegment!.getAttribute("data-pin-side")).toBe("left");
        expect(pinnedSegment!.getAttribute("data-pin-anchor")).toBe("fix");
        expect(centerSegment!.getAttribute("data-pin-side")).toBeNull();
        expect(centerSegment!.className).not.toContain("sticky");
    });

    test("a group whose last leaf is pinned right next to its center siblings splits by pin side", async () => {
        type Wide = { code: string };
        const grouped: ColumnDef<Wide>[] = [
            { id: "code", header: "Kode", cell: () => "x" },
            { id: "period", header: "Periode Kerja", columns: [
                { id: "qty", header: "Qty", cell: () => "1" },
                { id: "fix", header: "Fix", cell: () => "2" },
                { id: "state", header: "State", cell: () => "3" },
            ] },
        ];
        window.localStorage.setItem("period-adjacent-pinning", JSON.stringify({ left: [], right: ["state"] }));
        render(<DataTable tableId="period-adjacent" columns={grouped} data={[{ code: "A" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} />);
        await waitFor(() => expect(screen.getAllByRole("columnheader", { name: "Periode Kerja" })).toHaveLength(2));
        const [centerSegment, rightSegment] = screen.getAllByRole("columnheader", { name: "Periode Kerja" });
        expect(centerSegment!.getAttribute("colspan")).toBe("2");
        expect(centerSegment!.getAttribute("data-pin-side")).toBeNull();
        expect(centerSegment!.className).not.toContain("sticky");
        expect(rightSegment!.getAttribute("colspan")).toBe("1");
        expect(rightSegment!.getAttribute("data-pin-side")).toBe("right");
        expect(rightSegment!.getAttribute("data-pin-anchor")).toBe("state");
        // Every header row still spans the same number of leaf columns.
        const rows = [...screen.getByRole("table").querySelectorAll("thead tr")];
        expect([...rows[0]!.children].reduce((sum, cell) => sum + Number(cell.getAttribute("colspan") ?? 1), 0)).toBe(4);
    });

    test("grouped headers keep drag reorder: the group and its leaves are draggable, pinned headers are not", async () => {
        type Wide = { code: string };
        const grouped: ColumnDef<Wide>[] = [
            { id: "code", header: "Kode", cell: () => "x" },
            { id: "period", header: "Periode Kerja", columns: [
                { id: "qty", header: "Qty", cell: () => "1" },
                { id: "fix", header: "Fix", cell: () => "2" },
            ] },
        ];
        window.localStorage.setItem("period-drag-pinning", JSON.stringify({ left: ["code"], right: [] }));
        render(<DataTable tableId="period-drag" columns={grouped} data={[{ code: "A" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder />);
        await waitFor(() => expect(screen.getByRole("columnheader", { name: /^Kode/ }).getAttribute("data-pin-side")).toBe("left"));
        expect(screen.getByRole("columnheader", { name: "Periode Kerja" }).className).toContain("cursor-grab");
        expect(screen.getByRole("columnheader", { name: /^Qty/ }).className).toContain("cursor-grab");
        expect(screen.getByRole("columnheader", { name: /^Fix/ }).className).toContain("cursor-grab");
        expect(screen.getByRole("columnheader", { name: /^Kode/ }).className).not.toContain("cursor-grab");
    });

    test("a partly pinned group: only the unpinned segment drags", async () => {
        type Wide = { code: string };
        const grouped: ColumnDef<Wide>[] = [
            { id: "code", header: "Kode", cell: () => "x" },
            { id: "period", header: "Periode Kerja", columns: [
                { id: "qty", header: "Qty", cell: () => "1" },
                { id: "fix", header: "Fix", cell: () => "2" },
            ] },
        ];
        window.localStorage.setItem("period-split-pinning", JSON.stringify({ left: ["fix"], right: [] }));
        render(<DataTable tableId="period-split" columns={grouped} data={[{ code: "A" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder />);
        await waitFor(() => expect(screen.getAllByRole("columnheader", { name: "Periode Kerja" })).toHaveLength(2));
        const [pinnedSegment, centerSegment] = screen.getAllByRole("columnheader", { name: "Periode Kerja" });
        expect(pinnedSegment!.className).not.toContain("cursor-grab");
        expect(centerSegment!.className).toContain("cursor-grab");
    });

    test("renders a border around every header and body cell", () => {
        render(
            <DataTable
                tableId="grid-test"
                columns={columns}
                data={[{ code: "EMP001", name: "Karyawan A" }]}
                page={1}
                pageSize={25}
                total={1}
                onPageChange={() => {}}
                onPageSizeChange={() => {}}
                enableReorder={false}
                persistState={false}
            />,
        );

        const headerCells = screen.getAllByRole("columnheader");
        const bodyCells = screen.getAllByRole("cell");

        expect(headerCells.every((cell) => cell.className.includes("border-r"))).toBe(true);
        expect(bodyCells.every((cell) => cell.className.includes("border-r"))).toBe(true);
        expect(screen.getByRole("table").className).toContain("border");
    });

    test("resets malformed persisted column state instead of crashing", () => {
        window.localStorage.setItem("user-table-order", JSON.stringify({ code: true }));
        window.localStorage.setItem("user-table-visibility", JSON.stringify(["code"]));

        render(
            <DataTable
                tableId="user-table"
                columns={columns}
                data={[{ code: "EMP001", name: "Karyawan A" }]}
                page={1}
                pageSize={25}
                total={1}
                onPageChange={() => {}}
                onPageSizeChange={() => {}}
            />,
        );

        expect(screen.getByRole("table")).toBeTruthy();
        // Only user reorders are saved; the derived default order is never written back.
        expect(JSON.parse(window.localStorage.getItem("user-table-order") ?? "null")).toEqual([]);
        expect(screen.getAllByRole("columnheader").map((cell) => cell.dataset.columnId)).toEqual(["code", "name"]);
        expect(JSON.parse(window.localStorage.getItem("user-table-visibility") ?? "null")).toEqual({});
    });
});

describe("DataTable flexible pins", () => {
    beforeEach(() => window.localStorage.clear());
    function renderTable(tableId = "pin-grid", enableMultiSelect = false) {
        return render(<DataTable tableId={tableId} columns={columns} data={[{ code: "EMP001", name: "Karyawan A" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}}
            enableMultiSelect={enableMultiSelect} enableReorder={false} />);
    }
    function openSettings() {
        fireEvent.click(screen.getByRole("button", { name: "Kolom" }));
    }
    test("moves left and right pins to the table edges and restores order on unpin", () => {
        renderTable();
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Nama" }));
        fireEvent.click(screen.getByRole("button", { name: "Pin kiri Nama" }));
        expect(screen.getAllByRole("columnheader").map((header) => header.dataset.columnId)).toEqual(["name", "code"]);
        expect(screen.getAllByRole("cell").map((cell) => cell.dataset.columnId)).toEqual(["name", "code"]);
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Nama" }));
        fireEvent.click(screen.getByRole("button", { name: "Lepas pin Nama" }));
        expect(screen.getAllByRole("columnheader").map((header) => header.dataset.columnId)).toEqual(["code", "name"]);
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Kode" }));
        fireEvent.click(screen.getByRole("button", { name: "Pin kanan Kode" }));
        expect(screen.getAllByRole("columnheader").map((header) => header.dataset.columnId)).toEqual(["name", "code"]);
    });
    test("returns keyboard focus to the current pin trigger after pin and unpin", async () => {
        renderTable();
        const trigger = screen.getByRole("button", { name: "Atur pin Kode" });
        trigger.focus();
        fireEvent.click(trigger);
        fireEvent.click(screen.getByRole("button", { name: "Pin kiri Kode" }));
        await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("button", { name: "Atur pin Kode" })));
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Kode" }));
        fireEvent.click(screen.getByRole("button", { name: "Lepas pin Kode" }));
        await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("button", { name: "Atur pin Kode" })));
    });
    test("header pin controls do not sort and are absent from column settings", () => {
        const onSortingChange = vi.fn();
        render(<DataTable tableId="header-controls" columns={columns} data={[{ code: "EMP001", name: "Karyawan A" }]}
            page={1} pageSize={25} total={1} onPageChange={() => {}} onPageSizeChange={() => {}}
            onSortingChange={onSortingChange} enableReorder={true} />);
        fireEvent.click(within(screen.getByRole("columnheader", { name: "Kode" })).getByRole("button", { name: "Atur pin Kode" }));
        fireEvent.click(screen.getByRole("button", { name: "Pin kiri Kode" }));
        expect(onSortingChange).not.toHaveBeenCalled();
        expect(screen.queryByRole("dialog", { name: "Pin kolom Kode" })).toBeNull();
        openSettings();
        const settings = screen.getByRole("dialog", { name: "Pengaturan kolom" });
        expect(within(settings).queryByRole("button", { name: /Pin kiri|Pin kanan|Lepas pin/ })).toBeNull();
        expect(within(settings).getByRole("checkbox", { name: "Kode" })).toBeTruthy();
    });
    test("pins both header and body on either side and stores preferences", async () => {
        renderTable();
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Kode" }));
        fireEvent.click(await screen.findByRole("button", { name: "Pin kiri Kode" }));
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Nama" }));
        fireEvent.click(screen.getByRole("button", { name: "Pin kanan Nama" }));
        const codeHeader = screen.getByRole("columnheader", { name: "Kode" });
        expect(codeHeader.dataset.pinSide).toBe("left");
        expect(screen.getByRole("cell", { name: "EMP001" }).dataset.pinSide).toBe("left");
        expect(screen.getByRole("cell", { name: "Karyawan A" }).dataset.pinSide).toBe("right");
        await waitFor(() => expect(JSON.parse(localStorage.getItem("pin-grid-pinning")!)).toEqual({ left: ["code"], right: ["name"] }));
        fireEvent.click(screen.getByRole("button", { name: "Atur pin Kode" }));
        fireEvent.click(await screen.findByRole("button", { name: "Lepas pin Kode" }));
        expect(screen.getByRole("columnheader", { name: "Kode" }).dataset.pinSide).toBeUndefined();
    });
    test("remount restores pins while another table stays unpinned", () => {
        localStorage.setItem("pin-grid-pinning", '{"left":["code"],"right":["name"]}');
        const first = renderTable();
        expect(screen.getByRole("columnheader", { name: "Kode" }).dataset.pinSide).toBe("left");
        first.unmount();
        renderTable("other-grid");
        expect(screen.getByRole("columnheader", { name: "Kode" }).dataset.pinSide).toBeUndefined();
    });
    test("reset clears user pins while keeping the selection column sticky", async () => {
        localStorage.setItem("pin-grid-pinning", '{"left":["code"],"right":["name"]}');
        renderTable("pin-grid", true);
        openSettings();
        fireEvent.click(await screen.findByRole("button", { name: "Reset ke Default" }));
        fireEvent.keyDown(screen.getByRole("dialog", { name: "Pengaturan kolom" }), { key: "Escape" });
        expect(screen.getByRole("cell", { name: "EMP001" }).dataset.pinSide).toBeUndefined();
        expect(screen.getByRole("checkbox", { name: "Select row" }).closest("td")?.dataset.pinSide).toBe("left");
        expect(JSON.parse(localStorage.getItem("pin-grid-pinning")!)).toEqual({ left: [], right: [] });
    });
    test("two left pins include selection width and hidden pins stop contributing", async () => {
        const bounds = vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
            const width = this.dataset.columnId === "select" ? 40 : this.dataset.columnId === "code" ? 90 : 240;
            return new DOMRect(0, 0, width, 30);
        });
        localStorage.setItem("pin-grid-pinning", '{"left":["code","name"],"right":[]}');
        renderTable("pin-grid", true);
        expect(screen.getByRole("cell", { name: "Karyawan A" }).style.getPropertyValue("--column-pin-offset")).toBe("130px");
        openSettings();
        fireEvent.click(await screen.findByRole("checkbox", { name: "Kode" }));
        fireEvent.keyDown(screen.getByRole("dialog", { name: "Pengaturan kolom" }), { key: "Escape" });
        expect(screen.queryByRole("cell", { name: "EMP001" })).toBeNull();
        expect(screen.getByRole("cell", { name: "Karyawan A" }).style.getPropertyValue("--column-pin-offset")).toBe("40px");
        openSettings();
        fireEvent.click(await screen.findByRole("checkbox", { name: "Kode" }));
        fireEvent.keyDown(screen.getByRole("dialog", { name: "Pengaturan kolom" }), { key: "Escape" });
        expect(screen.getByRole("cell", { name: "EMP001" }).dataset.pinSide).toBe("left");
        expect(screen.getByRole("cell", { name: "Karyawan A" }).style.getPropertyValue("--column-pin-offset")).toBe("130px");
        bounds.mockRestore();
    });

    test("changing tableId preserves each table's saved pins", () => {
        localStorage.setItem("one-pinning", '{"left":["code"],"right":[]}');
        localStorage.setItem("two-pinning", '{"left":[],"right":["name"]}');
        const view = (tableId: string) => <DataTable tableId={tableId} columns={columns}
            data={[{ code: "EMP001", name: "Karyawan A" }]} page={1} pageSize={25} total={1}
            onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} />;
        const hook = render(view("one"));
        expect(screen.getByRole("cell", { name: "EMP001" }).dataset.pinSide).toBe("left");
        hook.rerender(view("two"));
        expect(screen.getByRole("cell", { name: "Karyawan A" }).dataset.pinSide).toBe("right");
        expect(JSON.parse(localStorage.getItem("one-pinning")!).left).toEqual(["code"]);
        expect(JSON.parse(localStorage.getItem("two-pinning")!).right).toEqual(["name"]);
    });

});

describe("DataTable row virtualization", () => {
    const manyRows = Array.from({ length: 500 }, (_, index) => ({ code: `EMP${index}`, name: `Karyawan ${index}` }));
    const renderTable = (virtualize?: boolean) => render(
        <DataTable tableId="virtual-test" columns={columns} data={manyRows} page={1} pageSize={500} total={500}
            onPageChange={() => {}} onPageSizeChange={() => {}} enableReorder={false} persistState={false}
            virtualize={virtualize} />,
    );

    afterEach(() => vi.restoreAllMocks());

    beforeEach(() => {
        window.localStorage.clear();
        // jsdom has no layout; give the scroll container a 600px viewport.
        vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(600);
        vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(800);
    });

    test("renders only the rows inside the viewport plus overscan", async () => {
        renderTable(true);
        await waitFor(() => expect(screen.getByRole("cell", { name: "EMP0" })).toBeTruthy());
        const bodyRows = screen.getByRole("table").querySelectorAll("tbody tr:not([aria-hidden])");
        expect(bodyRows.length).toBeGreaterThan(0);
        expect(bodyRows.length).toBeLessThan(60);
        expect(screen.queryByRole("cell", { name: "EMP499" })).toBeNull();
    });

    test("virtualizes by default", async () => {
        renderTable();
        await waitFor(() => expect(screen.getByRole("cell", { name: "EMP0" })).toBeTruthy());
        expect(screen.getByRole("table").querySelectorAll("tbody tr:not([aria-hidden])").length).toBeLessThan(60);
    });

    test("renders every row when virtualization is off", () => {
        renderTable(false);
        expect(screen.getByRole("table").querySelectorAll("tbody tr")).toHaveLength(500);
    });
});
