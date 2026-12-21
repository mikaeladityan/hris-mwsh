// Task dependency graph from a plan's task table ("| # | Track | Owner | Layer | ... | Depends |").
// render-board.ts runs it at render time and passes the result to board.html, which only draws it.
// Depends accepts ids ("T1, T2") and ranges ("T1–T7", "T1-T7", "T1..T7"). A range covers the table's
// tasks between its ends; a single id that names no task, or any other token, becomes a warning on the
// board instead of a Mermaid syntax error.
// Owner holds a position code (positions.ts). An older plan without the column gives owner "".
// The Execution Context lines "Team mode: `solo`" and "Positions: `SA=..; ARC=..`" give the holders;
// in solo mode every holder reads "solo".

import { isPosition, type Position } from "./positions.ts";

export type PlanNode = { id: string; layer: string; track: string; owner: Position | "" };
export type PlanGraph = {
    nodes: PlanNode[];
    edges: [string, string][];
    warnings: string[];
    mode: "solo" | "team" | "";
    positions: Partial<Record<Position, string>>;
};

const TASK_ID = /^T(\d+)$/;
const RANGE = /^T(\d+)\s*(?:[–—-]|\.\.)\s*T(\d+)$/;

// Mermaid label text: a double quote would end the label.
const label = (text: string): string => text.replace(/"/g, "#quot;");

const cells = (line: string): string[] => line.split("|").map((cell) => cell.trim());

const parsePositions = (markdown: string, graph: PlanGraph): void => {
    const mode = /^\s*-\s*Team mode:\s*`?(solo|team)\b/m.exec(markdown);
    if (mode) graph.mode = mode[1] as "solo" | "team";
    const line = /^\s*-\s*Positions:\s*`?([^`\n]*)/m.exec(markdown);
    if (!line) return;
    for (const pair of line[1]!.split(";")) {
        const [code, ...rest] = pair.split("=");
        const key = (code ?? "").trim().toUpperCase();
        if (!isPosition(key)) continue;
        graph.positions[key] = graph.mode === "solo" ? "solo" : label(rest.join("=").trim());
    }
};

export function parsePlanGraph(markdown: string): PlanGraph {
    const graph: PlanGraph = { nodes: [], edges: [], warnings: [], mode: "", positions: {} };
    parsePositions(markdown, graph);
    const lines = markdown.split("\n");
    const header = lines.findIndex((line) => /^\|\s*#\s*\|/.test(line) && /Depends/.test(line));
    if (header === -1) return graph;

    const columns = cells(lines[header]!);
    const iTrack = columns.indexOf("Track");
    const iLayer = columns.indexOf("Layer");
    const iOwner = columns.indexOf("Owner");
    const iDepends = columns.indexOf("Depends");
    const rows: { id: string; depends: string }[] = [];
    for (let i = header + 2; i < lines.length && lines[i]!.startsWith("|"); i += 1) {
        const row = cells(lines[i]!);
        const id = row[1] ?? "";
        if (!TASK_ID.test(id)) continue;
        const ownerCell = iOwner === -1 ? "" : (row[iOwner] ?? "").toUpperCase();
        const owner = isPosition(ownerCell) ? ownerCell : "";
        if (ownerCell && !owner) graph.warnings.push(`${id}: Owner "${label(ownerCell)}" is not a position code`);
        graph.nodes.push({ id, layer: label(row[iLayer] ?? ""), track: label(row[iTrack] ?? ""), owner });
        rows.push({ id, depends: iDepends === -1 ? "" : (row[iDepends] ?? "") });
    }

    const known = new Set(graph.nodes.map((node) => node.id));
    for (const { id, depends } of rows) {
        for (const token of depends.split(",").map((part) => part.trim()).filter(Boolean)) {
            if (/^[–—-]$/.test(token)) continue; // "–" means no dependency
            const range = RANGE.exec(token);
            const single = TASK_ID.exec(token);
            let ids: string[];
            if (range) {
                const [from, to] = [Number(range[1]), Number(range[2])];
                if (from > to) {
                    graph.warnings.push(`${id}: Depends "${token}" is a reversed range`);
                    continue;
                }
                // Only tasks of the table, never a number-by-number walk: "T1–T999999999" stays cheap.
                // A range skips the task itself, so "T1–T8" on T8 means T1 to T7.
                ids = graph.nodes
                    .map((node) => node.id)
                    .filter((dep) => dep !== id && Number(dep.slice(1)) >= from && Number(dep.slice(1)) <= to);
            } else if (single) {
                ids = [token];
            } else {
                graph.warnings.push(`${id}: Depends "${token}" is not a task id or range`);
                continue;
            }
            for (const dep of ids) {
                if (known.has(dep)) graph.edges.push([dep, id]);
                else graph.warnings.push(`${id}: Depends "${dep}" names no task in the table`);
            }
        }
    }
    return graph;
}
