#!/usr/bin/env bun
// Work queue per position (docs/team.md → Work queue).
//   bun run team:queue                     every position with work waiting
//   bun run team:queue --position ARC      the modules waiting for ARC
//   bun run team:queue --mine              the positions of this checkout's git email
// Source: the Status and Next columns of docs/prd/README.md → Features.
import { existsSync, readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import {
    POSITIONS,
    type Position,
    currentEmail,
    git,
    holderOf,
    parseTeam,
    policyFromBase,
    positionsOf,
    tableUnder,
} from "./team-config.ts";

/** Status lifecycle and the default next position (docs/prd/README.md → Status values). */
export const STATUS_NEXT: Record<string, string> = {
    idea: "SA",
    ready: "ARC",
    designed: "ARC",
    planned: "ARC",
    "contract-locked": "BE, FE",
    "in progress": "BE, FE",
    built: "ARC",
    qa: "QA",
    "qa-passed": "USER",
    implemented: "-",
};

export type QueueOwner = Position | "USER";

export interface FeatureRow {
    area: string;
    feature: string;
    module: string;
    status: string;
    next: QueueOwner[];
    plan?: string;
}

/** The first known status at the start of a Status cell, or `unknown`. */
export function statusOf(cell: string): string {
    const text = cell.trim().toLowerCase();
    const known = Object.keys(STATUS_NEXT).sort((a, b) => b.length - a.length);
    return known.find((s) => text.startsWith(s)) ?? "unknown";
}

function nextOf(cell: string): QueueOwner[] {
    return cell
        .split(",")
        .map((c) => c.trim().replace(/^`|`$/g, "").toUpperCase())
        .filter((c): c is QueueOwner => c === "USER" || (POSITIONS as readonly string[]).includes(c));
}

export function parseFeatures(markdown: string): FeatureRow[] {
    return tableUnder(markdown, "Features").map(([area = "", feature = "", module = "", status = "", next = "", plan = ""]) => {
        const link = plan.match(/\]\(([^)]*plans\/[^)]+\.md)\)/)?.[1];
        return {
            area,
            feature,
            module: module.replace(/`/g, ""),
            status: statusOf(status),
            next: nextOf(next),
            plan: link ? `docs/plans/${link.split("plans/")[1]}` : undefined,
        };
    });
}

export interface ModuleFacts {
    readme?: string;
    ui?: string;
    brCount: number;
    acCount: number;
    readyNote?: string;
    lastHandOff?: string;
}

/** Links and counts for one module folder, read from disk. */
export function moduleFacts(module: string, plan: string | undefined, read = readText): ModuleFacts {
    const dir = `docs/modules/${module}`;
    const readmePath = `${dir}/README.md`;
    const uiPath = `${dir}/ui.md`;
    const readme = read(readmePath);
    const facts: ModuleFacts = {
        readme: readme === undefined ? undefined : readmePath,
        ui: read(uiPath) === undefined ? undefined : uiPath,
        brCount: readme?.match(/^\| BR\d+ /gm)?.length ?? 0,
        acCount: readme?.match(/^\| AC\d+ /gm)?.length ?? 0,
    };
    if (readme) {
        const ready = readme.split(/^## Ready\s*$/m)[1];
        const firstLine = ready?.split(/\r?\n/).map((l) => l.trim()).find((l) => l && !l.startsWith("#"));
        if (firstLine) facts.readyNote = firstLine;
    }
    const planText = plan ? read(plan) : undefined;
    if (planText) facts.lastHandOff = lastHandOff(planText);
    return facts;
}

/**
 * The last hand-off that happened: a `## Ledger` row that mentions a hand-off and records a
 * commit SHA. Task-table rows (planned hand-offs) and empty ledgers give nothing.
 */
export function lastHandOff(planText: string): string | undefined {
    const ledger = planText.split(/^## Ledger\s*$/m)[1]?.split(/^## /m)[0];
    if (!ledger) return undefined;
    const rows = ledger
        .split(/\r?\n/)
        .filter((l) => l.startsWith("|") && /hand-off/i.test(l) && /\b[0-9a-f]{7,40}\b/.test(l));
    return rows[rows.length - 1]?.trim();
}

function readText(path: string): string | undefined {
    return existsSync(path) ? readFileSync(path, "utf8") : undefined;
}

/** The QA report path named in the plan's `QA report:` line. */
export function qaReportOf(planText: string | undefined): string | undefined {
    return planText?.match(/QA report:\s*`?(docs\/qa\/[^`\s|]+\.md)/)?.[1];
}

/**
 * A final QA result: the `Result:` value is exactly `PASS` (not the template's
 * `PASS | FAIL | PENDING`), and the sign-off names a person and a date (not `pending`).
 */
export function qaPassedWithSignOff(report: string): boolean {
    const line = report.split(/\r?\n/).find((l) => l.startsWith("Result:"));
    if (!line) return false;
    const [resultPart = "", signPart = ""] = line.split("·");
    if (resultPart.replace(/^Result:/, "").trim() !== "PASS") return false;
    const sign = signPart.match(/^\s*Sign-off:\s*(.+?)\s*$/)?.[1] ?? "";
    // "<name>, <YYYY-MM-DD>": a real name, not a placeholder.
    const match = sign.match(/^(.+?),\s*(\d{4}-\d{2}-\d{2})$/);
    if (!match) return false;
    const name = (match[1] ?? "").trim();
    return name.length > 0 && !/[<>|]/.test(name) && !/^(-+|tbd|n\/?a|pending|none|name)$/i.test(name);
}

/** The file at origin/main, or undefined when origin/main does not have it. */
function readOnMain(path: string): string | undefined {
    try {
        return git(["show", `origin/main:${path}`]);
    } catch {
        return undefined;
    }
}

/** The `Head commit:` SHA that a QA report signs. */
export function headCommitOf(report: string): string | undefined {
    return report.match(/^Head commit:\s*`?([0-9a-f]{7,40})`?/m)?.[1];
}

/** True when `sha` is an ancestor of origin/main (it is merged). */
function onMain(sha: string): boolean {
    return Bun.spawnSync(["git", "merge-base", "--is-ancestor", sha, "origin/main"]).exitCode === 0;
}

/**
 * Nobody writes `qa-passed`. A `qa` row whose plan's QA report has a final PASS and the sign-off
 * becomes `qa-passed` with `Next: USER`. The row shows as `implemented` only when all of these
 * hold:
 * - The report at origin/main has the final PASS and the sign-off.
 * - It signs the same `Head commit:` as the report in the checkout.
 * - That commit is an ancestor of origin/main.
 * An old PASS report for another commit never proves the release.
 */
export function deriveQaPassed(
    rows: FeatureRow[],
    read = readText,
    readMain: (path: string) => string | undefined = readOnMain,
    merged: (sha: string) => boolean = onMain,
): FeatureRow[] {
    return rows.map((row) => {
        if (row.status !== "qa" || !row.plan) return row;
        const report = qaReportOf(read(row.plan));
        const local = report ? read(report) : undefined;
        if (!report || !local || !qaPassedWithSignOff(local)) return row;
        const main = readMain(report);
        const head = headCommitOf(local);
        if (main && qaPassedWithSignOff(main) && head && headCommitOf(main) === head && merged(head)) {
            return { ...row, status: "implemented", next: [] };
        }
        return { ...row, status: "qa-passed", next: ["USER"] };
    });
}

export function queueFor(rows: FeatureRow[], owner: QueueOwner): FeatureRow[] {
    return rows.filter((r) => r.next.includes(owner));
}

export function render(rows: FeatureRow[], owners: QueueOwner[], holder: (o: QueueOwner) => string, read = readText): string {
    const out: string[] = [];
    for (const owner of owners) {
        const waiting = queueFor(rows, owner);
        out.push(`## ${owner} (${holder(owner)}) — ${waiting.length} waiting`);
        for (const row of waiting) {
            const facts = moduleFacts(row.module, row.plan, read);
            out.push(`- ${row.module} [${row.status}] ${row.feature}`);
            if (facts.readme) out.push(`    README: ${facts.readme} (BR ${facts.brCount}, AC ${facts.acCount})`);
            else out.push(`    README: none yet (docs/modules/${row.module}/)`);
            if (facts.ui) out.push(`    UI: ${facts.ui}`);
            if (row.plan) out.push(`    Plan: ${row.plan}`);
            if (facts.readyNote) out.push(`    Ready note: ${facts.readyNote}`);
            if (facts.lastHandOff) out.push(`    Last hand-off: ${facts.lastHandOff}`);
        }
        out.push("");
    }
    return out.join("\n");
}

const USAGE = "usage: team-queue.ts [--position SA|ARC|BE|FE|QA|USER] [--mine]";

function arg(name: string): string | undefined {
    const i = process.argv.indexOf(name);
    if (i < 0) return undefined;
    const value = process.argv[i + 1];
    if (value === undefined || value.startsWith("--") || value.trim() === "") {
        console.error(`${name} needs a value\n${USAGE}`);
        process.exit(2);
    }
    return value;
}

if (import.meta.main) {
    // Fetch the policy ref and origin/main first, for every form of the call: the holders come
    // from the policy ref (the job base), the released state from origin/main (docs/team.md → Work queue).
    const policy = policyFromBase();
    if (!policy.fetched) console.log(`note: ${policy.ref} tidak terjangkau — holders dari salinan terakhir`);
    try {
        git(["fetch", "--quiet", "origin", "main"]);
    } catch {
        console.log("note: origin/main tidak terjangkau — status rilis dari salinan terakhir");
    }
    const team = policy.config ?? parseTeam(await readFile("docs/team.md", "utf8"));
    const rows = deriveQaPassed(parseFeatures(await readFile("docs/prd/README.md", "utf8")));
    const holder = (o: QueueOwner) => (o === "USER" ? "user" : holderOf(team, o));
    let owners: QueueOwner[] = [...POSITIONS, "USER"];
    const position = arg("--position")?.toUpperCase();
    if (position) {
        if (position !== "USER" && !(POSITIONS as readonly string[]).includes(position)) {
            console.error(`unknown position ${position}; use one of ${POSITIONS.join(", ")}, USER`);
            process.exit(2);
        }
        owners = [position as QueueOwner];
    } else if (process.argv.includes("--mine")) {
        // The holders come from the policy ref, never from the working tree (docs/team.md → Position guard).
        if (!policy.config) {
            console.error(`docs/team.md di ${policy.ref} tidak bisa dibaca (${policy.error ?? "unknown"})`);
            process.exit(1);
        }
        if (policy.config.mode === "solo") {
            console.log("Mode: solo — showing every position");
        } else {
            const email = currentEmail();
            const held = positionsOf(policy.config, email);
            if (held.length === 0) {
                console.error(`Mode: team di ${policy.ref} — ${email || "(no user.email)"}: posisi belum terdaftar — jalankan start-feature`);
                process.exit(1);
            }
            owners = held;
        }
    }
    console.log(render(rows, owners, holder));
}
