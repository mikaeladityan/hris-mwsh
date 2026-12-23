import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { SIDEBAR_GROUPS } from "@/components/layout/sidebar.config";

const FEATURE_DIR = join(__dirname, "../../features/schedule");
const ROUTE_DIR = join(__dirname, "../../app/(application)/schedule");

function sourceFiles(dir: string): string[] {
    return readdirSync(dir).flatMap((name) => {
        const path = join(dir, name);
        if (statSync(path).isDirectory()) return sourceFiles(path);
        return /\.tsx?$/.test(name) ? [path] : [];
    });
}

/** The quoted strings and the JSX text of a file; comments and identifiers are not UI text. */
function uiText(source: string): string[] {
    const withoutComments = source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|\s)\/\/.*$/gm, "$1");
    const quoted = [...withoutComments.matchAll(/(["'`])((?:\\.|(?!\1)[^\\\n])*)\1/g)].map((match) => match[2] ?? "");
    const jsxText = [...withoutComments.matchAll(/>([^<>{}\n]+)</g)].map((match) => match[1] ?? "");
    // An all-caps token such as DRAFT or PERIOD_NOT_DRAFT is a wire code of the contract, not UI text.
    return [...quoted, ...jsxText].filter(
        (text) => /\s|^[A-Z]/.test(text.trim()) && !/^[@./]|^[a-z]+[A-Z_]/.test(text.trim()) && !/^[A-Z][A-Z0-9_]*$/.test(text.trim()),
    );
}

describe("AC126: UI names of the schedule feature (BR58)", () => {
    const words = [/roster/i, /draft/i, /pegawai/i];
    const files = [...sourceFiles(FEATURE_DIR), ...sourceFiles(ROUTE_DIR)];

    it("finds the feature files", () => {
        expect(files.length).toBeGreaterThan(10);
    });

    it.each(words.map((word) => [String(word), word] as const))("no UI text matches %s, in any letter case", (_name, word) => {
        const hits = files.flatMap((file) =>
            uiText(readFileSync(file, "utf8"))
                .filter((text) => word.test(text) && !/^\/|api\/|\$\{/.test(text))
                .map((text) => `${file}: ${text}`),
        );
        expect(hits).toEqual([]);
    });

    it("the sidebar group names the four menu items (UX-Q10, T68)", () => {
        const group = SIDEBAR_GROUPS.find(({ label }) => label === "Jadwal Kerja");
        expect(group?.items.map(({ title }) => title)).toEqual(["Pola Kerja", "Penetapan Pola", "Jadwal Mingguan", "Siklus"]);
        const text = [...(group?.keywords ?? []), ...(group?.items.map(({ title }) => title) ?? [])].join(" ");
        expect(text).not.toMatch(/roster|draft|pegawai/i);
    });
});
