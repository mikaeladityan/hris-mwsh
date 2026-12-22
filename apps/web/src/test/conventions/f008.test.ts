import { test, expect } from "vitest";
import { Project } from "ts-morph";
import { f008 } from "../../../scripts/conventions/f008-column-label.js";
import { rules } from "../../../scripts/conventions/index.js";

const columns = (code: string, path = "src/features/user/components/columns.tsx"): Project => {
    const p = new Project({ useInMemoryFileSystem: true, compilerOptions: { jsx: 4 } });
    p.createSourceFile(path, code);
    return p;
};

test("F008: flags a renderer header without meta.label", () => {
    const v = f008.check(columns(`export const c = [{ id: "net_salary", header: () => <span>Net Salary</span> }];`));
    expect(v).toHaveLength(1);
    expect(v[0]!.rule).toBe("F008");
    expect(v[0]!.severity).toBe("error");
});

test("F008: flags a function expression header and a meta without label", () => {
    const v = f008.check(columns(
        `export const c = [
            { accessorKey: "moq", header: function () { return <span>MOQ</span>; } },
            { id: "lt", header: () => <span>LT</span>, meta: { headerClassName: "px-3" } },
        ];`,
    ));
    expect(v).toHaveLength(2);
});

test("F008: passes a renderer header with a literal or a dynamic meta.label", () => {
    const v = f008.check(columns(
        `const name = "Keuangan A";
         export const c = [
            { id: "net_salary", header: () => <span>Net Salary</span>, meta: { label: "Net Salary" } },
            { id: \`loc-\${name}\`, header: () => <span>{name}</span>, meta: { label: name } },
         ];`,
    ));
    expect(v).toEqual([]);
});

test("F008: passes string, template, and identifier headers", () => {
    const v = f008.check(columns(
        `const name = "Keuangan A";
         export const c = [
            { id: "moq", header: "MOQ" },
            { id: "a", header: \`Lokasi \${name}\` },
            { id: "b", header: name },
         ];`,
    ));
    expect(v).toEqual([]);
});

test("F008: flags a factory column with a shorthand id", () => {
    const v = f008.check(columns(
        `export const leaf = (id: string, text: string) => ({ id, header: () => <span>{text}</span> });`,
    ));
    expect(v).toHaveLength(1);
});

test("F008: flags a header built by a helper call", () => {
    const v = f008.check(columns(
        `const plainHeader = (label: string) => () => <span>{label}</span>;
         export const c = [
            { id: "member_count", header: plainHeader("Jumlah Karyawan") },
            { id: "status", header: plainHeader("Status"), meta: { label: "Status" } },
         ];`,
    ));
    expect(v).toHaveLength(1);
    expect(v[0]!.line).toBe(3);
});

test("F008: flags a spread column whose header is replaced by a renderer", () => {
    const v = f008.check(columns(
        `declare const column: { accessorKey: string; meta?: { label?: string } };
         export const a = { ...column, header: () => <span>Produk</span> };
         export const b = { ...column, header: () => <span>Produk</span>, meta: { ...column.meta, label: "Produk" } };
         export const c = { ...column, header: "Materials" };`,
    ));
    expect(v).toHaveLength(1);
    expect(v[0]!.line).toBe(2);
});

test("F008: flags an empty string header without meta.label", () => {
    const v = f008.check(columns(
        `export const c = [
            { id: "actions", header: "" },
            { id: "more", header: "  " },
            { id: "ok", header: "", meta: { label: "Aksi" } },
         ];`,
    ));
    expect(v.map((item) => item.line)).toEqual([2, 3]);
});

test("F008: skips group columns, the select column, and objects without a column id", () => {
    const v = f008.check(columns(
        `export const c = [
            { id: "group", header: () => <span>Periode Kerja</span>, columns: [{ id: "qty", header: "Qty" }] },
            { id: "select", header: () => <input type="checkbox" /> },
            { header: () => <span>Not a column</span> },
         ];`,
    ));
    expect(v).toEqual([]);
});

test("F008: skips test files", () => {
    const v = f008.check(columns(
        `export const c = [{ id: "net_salary", header: () => <span>Net Salary</span> }];`,
        "src/test/components/table/column-settings.test.tsx",
    ));
    expect(v).toEqual([]);
});

test("F008: the runner registry holds the rule as an error", () => {
    const registered = rules.find((rule) => rule.id === "F008");
    expect(registered).toBe(f008);
    expect(registered?.severity).toBe("error");
});
