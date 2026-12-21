// Team positions (docs/team.md → Positions) in hand-off order: SA → ARC → BE / FE → ARC (records) → QA. ARC appears once; its records tasks sit in the ARC group.
// plan-graph.ts reads them from a plan's Owner column and Execution Context; render-board.ts
// labels each module doc with the position that owns it (module-documentation → Owners).

export const POSITIONS = ["SA", "ARC", "BE", "FE", "QA"] as const;
export type Position = (typeof POSITIONS)[number];

export const isPosition = (value: string): value is Position => (POSITIONS as readonly string[]).includes(value);

// README.md and ui.md hold the requirements (SA). api.md, data.md, and flow.md are technical (ARC).
const DOC_OWNER: Record<string, Position> = {
    "README.md": "SA",
    "ui.md": "SA",
    "api.md": "ARC",
    "data.md": "ARC",
    "flow.md": "ARC",
};

export const moduleDocOwner = (name: string): Position | null => DOC_OWNER[name] ?? null;
