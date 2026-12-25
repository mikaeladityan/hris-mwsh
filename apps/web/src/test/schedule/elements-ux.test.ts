import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

// T71 (L230): every row of the `Elements` tables of the UX screens in `docs/modules/schedule/ui.md` and every line of the permission
// matrix has one named test, or a recorded reason why it has none yet. The test reads `ui.md`, so a new row fails here until
// somebody adds a test or a reason. A named test must exist in its file: the title is searched, so a renamed test breaks the link.

const UI_MD = resolve(__dirname, "../../../../../docs/modules/schedule/ui.md");
const TEST_DIR = __dirname;

type Entry = { file: string; test: string } | { pending: string };
const covered = (file: string, test: string): Entry => ({ file, test });
const pending = (reason: string): Entry => ({ pending: reason });

const FORM = "work-hours-form.test.tsx";
const LIST = "roster-list.test.tsx";
const GRID = "roster-grid.test.tsx";
const FILL = "roster-fill.test.tsx";
const CYCLE = "cycle-form.test.tsx";

const SCREENS: Record<string, { heading: string; rows: Record<string, Entry> }> = {
    "Atur Jam Kerja": {
        heading: "### Atur Jam Kerja `/schedule/patterns/new` (UX delta)",
        rows: {
            Perusahaan: pending("the company select is hidden for one company and has no screen test; the lookup is the settings lookup"),
            "Group fields": covered(FORM, "shows the default break from Settings and the start date from the lookup at once"),
            "Berbeda per minggu (BR61)": covered(FORM, "the switch opens a tab for each week and names the rule once (AC138)"),
            "Tambah Periode (BR62)": covered(FORM, "Tambah Periode adds a second period and Hapus Periode removes it (AC147)"),
            "Tambah Hari Berbeda": covered(FORM, "a different day takes a weekday from the first row"),
            "Shift list (type Shift)": pending("the shift rows have no screen test; the shared schema tests cover the shift rule (AC3)"),
            "Berlaku untuk": pending("the target lookups are faked out of the form test; no test of the level choice"),
            "Mulai Berlaku": covered(FORM, "shows the default break from Settings and the start date from the lookup at once"),
            "Tambah Kelompok": covered(FORM, "shows group 1 created and group 2 without an assignment, then retries group 2 only"),
            "Tambah Pola Kerja": covered(FORM, "saves after the name, the start, the end, and the save button"),
            "Result view": covered(FORM, "shows group 1 created and group 2 without an assignment, then retries group 2 only"),
        },
    },
    "Daftar Jadwal Mingguan": {
        heading: "### Daftar Jadwal Mingguan `/schedule/rosters`",
        rows: {
            Table: covered(LIST, "shows the row with the location first, the period, the revision, the status in words, and the employee count; no Buat button"),
            Filters: covered(LIST, "a status choice writes the URL and starts at page 1"),
            "Sidebar badge": covered("roster-badge.test.tsx", "counts the rows that wait for approval for the approve key"),
            "Row action Setujui (status Diajukan, approve key)": covered(LIST, "has no approve button in the row: Setujui goes through the grid page so the approver sees the plan (AC23)"),
        },
    },
    "Jadwal Mingguan (grid)": {
        heading: "### Jadwal Mingguan (grid) `/schedule/rosters/week` and `/schedule/rosters/$id`",
        rows: {
            "Header, facts": covered(GRID, "lists the findings in two groups and marks the cell (AC109)"),
            "Week navigator": covered(GRID, "the arrows move the period start by one period and the header names the period"),
            "Filter bar": covered(GRID, "the search box writes the URL filter, and Tampilkan Semua clears it (AC133)"),
            "Mixed rows": covered(GRID, "paints the fixed row and says that one row was skipped"),
            "Location select": pending("the location is a URL value without a select (ledger T67)"),
            Grid: covered(GRID, "a chip and a click set the cell, and Urungkan reverts it"),
            Palette: covered(GRID, "a chip and a click set the cell, and Urungkan reverts it"),
            Paint: covered(GRID, "a drag over a run paints each cell of it as one edit"),
            Urungkan: covered(GRID, "a chip and a click set the cell, and Urungkan reverts it"),
            "Cell marks": covered(GRID, "lists the findings in two groups and marks the cell (AC109)"),
            "Footer counts": covered(GRID, "shows the counts of the day and of the employee, and the holiday mark in the header"),
            "Tambah Karyawan": pending("not built: the candidates list of the board is not wired (ledger T67)"),
            "Simpan Konsep (primary while unsaved changes exist)": covered(GRID, "creates the Konsep at the first save: board id null, the entries, and the keys (BR54)"),
            "Isi Sekaligus (side panel)": covered(FILL, "needs employees, days, and a value; shows the preview; then fills with the version pairs of the preview"),
            "Versions in the panels": covered(FILL, "needs employees, days, and a value; shows the preview; then fills with the version pairs of the preview"),
            "Isi dari Siklus (side panel)": covered(FILL, "Minggu ini saja fills the screen cells locally and sends nothing to the server"),
            "Salin dari Minggu Lain (in Lainnya)": covered(FILL, "defaults to the previous week and copies into the saved Konsep with its row version"),
            "Findings panel": covered(GRID, "lists the findings in two groups and marks the cell (AC109)"),
            "Save error ATTENDANCE_EXISTS": covered(GRID, "a 422 ATTENDANCE_EXISTS shows the Alert, marks the cell that the body names, and keeps the local cells (AC69)"),
            'Ajukan (Konsep, primary when nothing is unsaved, else disabled with "Simpan perubahan dulu")': covered(GRID, "the Ajukan dialog names all employees and asks a reason for each fired WARN rule (AC19)"),
            "Kembalikan (Diajukan)": covered(GRID, "Kembalikan needs a reason"),
            "Setujui (Diajukan, primary)": covered(GRID, "a Diajukan roster shows Kembalikan and Setujui, and no edit control"),
            "Kunci Jadwal (Disetujui, primary)": covered(GRID, "a Disetujui roster shows Kunci Jadwal, and a Terkunci head shows Buat Revisi and Ubah Satu Hari"),
            "Buat Revisi (Terkunci, head)": covered(GRID, "a Disetujui roster shows Kunci Jadwal, and a Terkunci head shows Buat Revisi and Ubah Satu Hari"),
            "Ubah Satu Hari (cell menu of a Terkunci head, any date of the period within the window)": covered("roster-correction.test.tsx", "shows the Area WFA choice for WFA only and sends the area with the work mode"),
            "Revision table": pending("not built: the revisions of the board read have no table yet"),
        },
    },
    Siklus: {
        heading: "### Siklus `/schedule/cycles`, `/schedule/cycles/new`, `/schedule/cycles/$id` (UX delta)",
        rows: {
            "List table": covered(CYCLE, "shows the name first with the weeks, the members, and the status, and the primary action Tambah Siklus"),
            Filters: covered(CYCLE, "a status choice writes the URL and starts at page 1"),
            "Header fields": covered(CYCLE, "loads the header, the week tabs, and the recap of the whole Siklus"),
            "Week tabs and grid": covered(CYCLE, "paint in the form changes the recap and the save sends the day numbers with the row version (AC130)"),
            "Footer counts": pending("the footer of the grid is shared with the board; no Siklus-specific test"),
            "Rekap Siklus": covered(CYCLE, "loads the header, the week tabs, and the recap of the whole Siklus"),
            "Simpan or Tambah Siklus": covered(CYCLE, "a new Siklus with an empty header shows the problems and sends nothing"),
            "Row action Nonaktifkan or Aktifkan": covered(CYCLE, "an active Siklus offers Nonaktifkan, an inactive one offers Aktifkan"),
        },
    },
    "Jadwal Saya": {
        heading: "### Jadwal Saya `/me/schedule` (employee shell)",
        rows: {
            "Day card": covered("my-schedule.page.test.tsx", "shows the Tempat Kerja badge and the Area WFA name of a WFA day"),
            "Date strip": covered("my-schedule.page.test.tsx", "has a strip of the first seven days; a tap moves the focus to the card of that day"),
            "Periods of a split day": covered("my-schedule.page.test.tsx", "shows every period of a split day, with its break and its area"),
            "Empty state": covered("my-schedule.page.test.tsx", "shows the message for an account without an employee (empty days)"),
        },
    },
};

const MATRIX: Record<string, Entry> = {
    "View patterns, assignments, jadwal mingguan, Siklus (schedule:read)": covered("../layout/sidebar.permissions.test.ts", "hides the Jadwal Kerja group from a user without schedule:read"),
    "Create or change pattern, version, assignment (schedule:manage)": covered("pattern-list.test.tsx", "hides every action from a user with schedule:read only"),
    "Atur Jam Kerja (the quick form calls the pattern and assignment routes: schedule:manage)": pending("the route guard of /schedule/patterns/new has no test (T72 reviews the permission layers)"),
    "Import assignments from CSV: template, preview, execute, status (schedule:manage)": covered("import/import-button.test.tsx", "shows for schedule:manage and opens the import page"),
    "Edit, copy, fill, submit jadwal mingguan of the own location (schedule:roster:manage)": pending("the screen tests fake <Can>; no test of the hidden palette for a reader (T72)"),
    "Add, edit, or deactivate a Siklus of the own location (schedule:roster:manage)": covered(CYCLE, "a reader sees the grid without the palette"),
    "Return or approve a jadwal mingguan (schedule:roster:approve)": pending("the screen tests fake <Can> (T72)"),
    "Lock, revise, change one day (schedule:roster:lock)": pending("the screen tests fake <Can> (T72)"),
    "Read own planned work (GET /api/app/me/schedule, no key)": covered("my-schedule.page.test.tsx", "shows today first with the time, the zone label, and the break"),
};

const normalize = (cell: string): string => cell.replace(/`/g, "").replace(/\s+/g, " ").trim();

/** The first cell of each row of the first table after a heading. */
function rowsAfter(markdown: string, heading: string): string[] {
    const start = markdown.indexOf(`\n${heading}\n`);
    if (start < 0) return [];
    const rest = markdown.slice(start + heading.length + 2);
    const next = rest.search(/\n#{2,4} /);
    const section = next < 0 ? rest : rest.slice(0, next);
    return section
        .split("\n")
        .filter((line) => line.startsWith("| ") && !line.startsWith("| Element") && !line.startsWith("|---"))
        .map((line) => normalize(line.split("|")[1] ?? ""));
}

const markdown = readFileSync(UI_MD, "utf8");
const exists = (file: string, test: string): boolean => {
    try {
        return readFileSync(resolve(TEST_DIR, file), "utf8").includes(test);
    } catch {
        return false;
    }
};

describe("T71: each Elements row of the UX screens has a named test or a recorded reason (L230)", () => {
    for (const [screen, { heading, rows }] of Object.entries(SCREENS)) {
        describe(screen, () => {
            const found = rowsAfter(markdown, heading);

            it("ui.md has the screen with rows", () => {
                expect(found.length).toBeGreaterThan(0);
            });

            it("every row of ui.md is in the map, and the map holds no row that ui.md dropped", () => {
                expect([...found].sort()).toEqual(Object.keys(rows).sort());
            });

            it.each(Object.entries(rows))("row %s", (_label, entry) => {
                if ("pending" in entry) {
                    expect(entry.pending.length).toBeGreaterThan(10);
                    return;
                }
                expect(exists(entry.file, entry.test), `${entry.file} has no test titled "${entry.test}"`).toBe(true);
            });
        });
    }
});

describe("T71: each line of the permission matrix has a named test or a recorded reason", () => {
    const fromMatrix = markdown.slice(markdown.indexOf("\n## Permission matrix") + 1);
    // The matrix ends at the next heading, so a line added to it fails the comparison below.
    const section = fromMatrix.slice(0, fromMatrix.indexOf("\n## ", 3) < 0 ? undefined : fromMatrix.indexOf("\n## ", 3));
    const lines = section
        .split("\n")
        .filter((line) => line.startsWith("| ") && !line.startsWith("| Action") && !line.startsWith("|---"))
        .map((line) => normalize(line.split("|")[1] ?? ""));

    it("the map matches the lines of ui.md", () => {
        expect([...lines].sort()).toEqual(Object.keys(MATRIX).sort());
    });

    it.each(Object.entries(MATRIX))("line %s", (_label, entry) => {
        if ("pending" in entry) {
            expect(entry.pending.length).toBeGreaterThan(10);
            return;
        }
        expect(exists(entry.file, entry.test), `${entry.file} has no test titled "${entry.test}"`).toBe(true);
    });
});
