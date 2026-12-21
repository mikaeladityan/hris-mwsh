import { describe, expect, test } from "bun:test";
import { parsePlanGraph } from "./plan-graph.ts";

const plan = (rows: string[]): string =>
    ["# Plan", "", "| # | Track | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |", "|---|---|---|---|---|---|---|---|", ...rows, "", "Notes"].join("\n");

describe("parsePlanGraph", () => {
    test("reads nodes and comma-separated dependencies", () => {
        const graph = parsePlanGraph(plan([
            "| T1 | contract | shared contract | a | s | r | v | – |",
            "| T2 | be | service | b | s | r | v | T1 |",
            "| T3 | docs | docs | c | s | r | v | T1, T2 |",
        ]));
        expect(graph.nodes.map((node) => node.id)).toEqual(["T1", "T2", "T3"]);
        expect(graph.edges).toEqual([["T1", "T2"], ["T1", "T3"], ["T2", "T3"]]);
        expect(graph.warnings).toEqual([]);
    });

    test("expands a range written with an en dash, a hyphen, or two dots", () => {
        const graph = parsePlanGraph(plan([
            "| T1 | be | a | f | s | r | v | – |",
            "| T2 | be | a | f | s | r | v | – |",
            "| T3 | be | a | f | s | r | v | – |",
            "| T4 | docs | docs | f | s | r | v | T1–T3 |",
            "| T5 | docs | docs | f | s | r | v | T1-T2 |",
            "| T6 | docs | docs | f | s | r | v | T2..T3 |",
        ]));
        expect(graph.edges).toEqual([
            ["T1", "T4"], ["T2", "T4"], ["T3", "T4"],
            ["T1", "T5"], ["T2", "T5"],
            ["T2", "T6"], ["T3", "T6"],
        ]);
        expect(graph.warnings).toEqual([]);
    });

    test("warns about a token that is not a task id and keeps it out of the graph", () => {
        const graph = parsePlanGraph(plan([
            "| T1 | be | a | f | s | r | v | – |",
            "| T2 | be | a | f | s | r | v | T1, after merge, T9 |",
        ]));
        expect(graph.edges).toEqual([["T1", "T2"]]);
        expect(graph.warnings).toEqual(['T2: Depends "after merge" is not a task id or range', 'T2: Depends "T9" names no task in the table']);
    });

    test("expands a range only over tasks in the table, so a huge range stays cheap", () => {
        const graph = parsePlanGraph(plan([
            "| T1 | be | a | f | s | r | v | – |",
            "| T2 | be | a | f | s | r | v | – |",
            "| T3 | docs | docs | f | s | r | v | T1–T999999999 |",
        ]));
        expect(graph.edges).toEqual([["T1", "T3"], ["T2", "T3"]]);
        expect(graph.warnings).toEqual([]);
    });

    test("escapes quotes in node labels", () => {
        const graph = parsePlanGraph(plan(['| T1 | be | "service" | f | s | r | v | – |']));
        expect(graph.nodes[0]).toEqual({ id: "T1", layer: "#quot;service#quot;", track: "be", owner: "" });
    });

    test("returns an empty graph without a task table", () => {
        expect(parsePlanGraph("# Plan\n\nNo table.")).toEqual({ nodes: [], edges: [], warnings: [], mode: "", positions: {} });
    });
});

const ownedPlan = (rows: string[], context: string[]): string =>
    [
        "# Plan",
        "",
        "| # | Track | Owner | Layer | Files | REQUIRED SKILL | Rules | Verification | Depends |",
        "|---|---|---|---|---|---|---|---|---|",
        ...rows,
        "",
        "## Execution Context",
        "",
        ...context,
    ].join("\n");

describe("parsePlanGraph positions", () => {
    test("reads the Owner position of each task and the holders in team mode", () => {
        const graph = parsePlanGraph(ownedPlan(
            [
                "| T1 | contract | ARC | migration | a | s | r | v | – |",
                "| T2 | be | BE | service | b | s | r | v | T1 |",
                "| T3 | qa | qa | black box | c | s | r | v | T2 |",
            ],
            ["- Team mode: `team`", "- Positions: `SA=Rina; ARC=Budi; BE=Budi; FE=Sari; QA=n/a`"],
        ));
        expect(graph.nodes.map((node) => node.owner)).toEqual(["ARC", "BE", "QA"]);
        expect(graph.mode).toBe("team");
        expect(graph.positions).toEqual({ SA: "Rina", ARC: "Budi", BE: "Budi", FE: "Sari", QA: "n/a" });
        expect(graph.warnings).toEqual([]);
    });

    test("shows every holder as solo in solo mode", () => {
        const graph = parsePlanGraph(ownedPlan(
            ["| T1 | be | BE | service | a | s | r | v | – |"],
            ["- Team mode: `solo`", "- Positions: `SA=Dev; ARC=Dev; BE=Dev; FE=Dev; QA=Dev`"],
        ));
        expect(graph.mode).toBe("solo");
        expect(graph.positions).toEqual({ SA: "solo", ARC: "solo", BE: "solo", FE: "solo", QA: "solo" });
    });

    test("reads a plan mini without backticks and without a Rules column", () => {
        const mini = [
            "| # | Track | Owner | Layer | Files | REQUIRED SKILL | Verification | Depends |",
            "|---|---|---|---|---|---|---|---|",
            "| T1 | be | BE | fix | a | s | v | – |",
            "| T2 | qa | QA | black box | a | s | v | T1 |",
            "",
            "- Team mode: team",
            "- Positions: SA=n/a; ARC=n/a; BE=Budi; FE=n/a; QA=Tono",
        ].join("\n");
        const graph = parsePlanGraph(mini);
        expect(graph.nodes.map((node) => node.owner)).toEqual(["BE", "QA"]);
        expect(graph.edges).toEqual([["T1", "T2"]]);
        expect(graph.positions).toEqual({ SA: "n/a", ARC: "n/a", BE: "Budi", FE: "n/a", QA: "Tono" });
    });

    test("keeps a task without an Owner next to owned tasks", () => {
        const graph = parsePlanGraph(ownedPlan(
            ["| T1 | be | BE | service | a | s | r | v | – |", "| T2 | be |  | route | b | s | r | v | T1 |"],
            [],
        ));
        expect(graph.nodes.map((node) => [node.id, node.owner])).toEqual([["T1", "BE"], ["T2", ""]]);
        expect(graph.edges).toEqual([["T1", "T2"]]);
    });

    test("warns about an Owner that is not a position code and leaves it unassigned", () => {
        const graph = parsePlanGraph(ownedPlan(["| T1 | be | backend dev | service | a | s | r | v | – |"], []));
        expect(graph.nodes[0]?.owner).toBe("");
        expect(graph.warnings).toEqual(['T1: Owner "BACKEND DEV" is not a position code']);
    });
});

describe("moduleDocOwner", () => {
    test("maps requirement docs to SA and technical docs to ARC", async () => {
        const { moduleDocOwner } = await import("./positions.ts");
        expect(["README.md", "ui.md", "api.md", "data.md", "flow.md", "notes.md"].map(moduleDocOwner)).toEqual(["SA", "SA", "ARC", "ARC", "ARC", null]);
    });
});
