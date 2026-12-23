import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { ASSIGNMENT_IMPORT_TEMPLATE_FILENAME, ASSIGNMENT_IMPORT_UPLOAD_RULE } from "@/features/schedule/import/import.rules";

// T52 (L230): every row of the `Elements` table of "Impor Penetapan" in `docs/modules/schedule/ui.md` and the import line of the
// permission matrix have one named test. The test reads `ui.md`, so a new row fails here until somebody adds a test. A named test
// must exist in its file: the title is searched, so a renamed test breaks the link.

const UI_MD = resolve(__dirname, "../../../../../../docs/modules/schedule/ui.md");
const TEST_DIR = resolve(__dirname);
const WIZARD = "import-wizard.test.tsx";
const BUTTON = "import-button.test.tsx";
const QUERIES = "import.queries.test.ts";
const ROUTES = "import.routes.test.ts";
const HOOKS = "use.import.test.tsx";

type Entry = { file: string; test: string };
const covered = (file: string, test: string): Entry => ({ file, test });

const ROWS: Record<string, Entry> = {
  "Unduh Template": covered(ROUTES, "the template route streams the API file with its headers and BOM"),
  "Rules block": covered(WIZARD, "shows the required headers and the limits from the config, and the template button"),
  "Upload control": covered(WIZARD, "refuses a wrong file type on the screen and does not upload (AC93)"),
  "Preview counts": covered(WIZARD, "shows the counts and the close count"),
  "Row error table": covered(WIZARD, "the row error table shows the row number and the message, 20 rows a page (AC88)"),
  "Jalankan Impor": covered(WIZARD, "enables Jalankan Impor with valid rows and disables it with none (AC101)"),
  "Progress loader": covered(WIZARD, "shows the loader with the percent while the run is active"),
  Result: covered(WIZARD, "shows the result with `closed` and a link to the list after completed"),
  "Lihat Penetapan": covered(WIZARD, "shows the result with `closed` and a link to the list after completed"),
};

const MATRIX_LINE = "Import assignments from CSV: template, preview, execute, status (schedule:manage)";
const MATRIX: Entry[] = [
  covered(BUTTON, "shows for schedule:manage and opens the import page"),
  covered(BUTTON, "is hidden without schedule:manage"),
  covered(HOOKS, "the status hook does not call the service without schedule:manage (schedule:roster:manage is not enough)"),
  covered(QUERIES, "stops at completed and failed"),
];

const normalize = (cell: string): string => cell.replace(/`/g, "").replace(/\s+/g, " ").trim();
const markdown = readFileSync(UI_MD, "utf8");

function rowLines(heading: string): string[] {
  const start = markdown.indexOf(`\n${heading}\n`);
  if (start < 0) return [];
  const rest = markdown.slice(start + heading.length + 2);
  const next = rest.search(/\n#{2,4} /);
  return (next < 0 ? rest : rest.slice(0, next))
    .split("\n")
    .filter((line) => line.startsWith("| ") && !line.startsWith("| Element") && !line.startsWith("|---"));
}

const exists = (file: string, test: string): boolean => {
  try {
    return readFileSync(resolve(TEST_DIR, file), "utf8").includes(test);
  } catch {
    return false;
  }
};

describe("T52: each Elements row of Impor Penetapan has a named test", () => {
  const lines = rowLines("### Impor Penetapan `/schedule/assignments/import`");
  const found = lines.map((line) => normalize(line.split("|")[1] ?? ""));

  it("ui.md has the screen with rows", () => {
    expect(found.length).toBe(9);
  });

  it("every row of ui.md is in the map, and the map holds no row that ui.md dropped", () => {
    expect([...found].sort()).toEqual(Object.keys(ROWS).sort());
  });

  it.each(Object.entries(ROWS))("row %s", (_label, entry) => {
    expect(exists(entry.file, entry.test), `${entry.file} has no test titled "${entry.test}"`).toBe(true);
  });

  it("the template file name of ui.md is the name that the web uses", () => {
    const row = lines.find((line) => normalize(line.split("|")[1] ?? "") === "Unduh Template") ?? "";
    expect(row).toContain(ASSIGNMENT_IMPORT_TEMPLATE_FILENAME);
  });

  it("the upload rule names the preview operation of the row Upload control and no text field", () => {
    const row = lines.find((line) => normalize(line.split("|")[1] ?? "") === "Upload control") ?? "";
    expect(row).toContain(ASSIGNMENT_IMPORT_UPLOAD_RULE.apiPath);
    expect(ASSIGNMENT_IMPORT_UPLOAD_RULE.fields ?? []).toEqual([]);
  });

  it("the row Lihat Penetapan names the list route", () => {
    const row = lines.find((line) => normalize(line.split("|")[1] ?? "") === "Lihat Penetapan") ?? "";
    expect(row).toContain("/schedule/assignments");
  });
});

describe("T52: the import line of the permission matrix has named tests", () => {
  it("ui.md still has the line", () => {
    const lines = markdown.split("\n").filter((line) => line.startsWith("| ")).map((line) => normalize(line.split("|")[1] ?? ""));
    expect(lines).toContain(MATRIX_LINE);
  });

  it.each(MATRIX.map((entry) => [entry.test, entry] as const))("%s", (_title, entry) => {
    expect(exists(entry.file, entry.test), `${entry.file} has no test titled "${entry.test}"`).toBe(true);
  });
});
